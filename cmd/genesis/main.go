package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"galben.org/node/internal/block"
	"galben.org/node/internal/genesis"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/monetary"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}

		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return errors.New("missing command")
	}

	switch args[0] {
	case "create":
		return create(args[1:])

	case "verify":
		return verify(args[1:])

	case "help", "-h", "--help":
		printUsage()
		return nil

	default:
		printUsage()
		return fmt.Errorf("unknown command: %s", args[0])
	}
}

func printUsage() {
	fmt.Println("Galben Genesis CLI")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Printf("  galben-genesis create --network %s --timestamp <unix> --output <file>\n", networkName)
	fmt.Printf("  galben-genesis verify --network %s --input <file>\n", networkName)
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  create    Generate and sign a genesis block")
	fmt.Println("  verify    Verify the original genesis block")
}

func create(args []string) error {
	flags := flag.NewFlagSet("create", flag.ContinueOnError)

	network := flags.String("network", "", "Network name")
	timestamp := flags.Uint64("timestamp", 0, "Genesis Unix timestamp")
	output := flags.String("output", "", "Genesis output file")

	if err := flags.Parse(args); err != nil {
		return err
	}

	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}

	if *network != networkName {
		return fmt.Errorf("this binary only supports %s", networkName)
	}

	if genesisHash != "" {
		return fmt.Errorf("%s genesis is already configured", networkName)
	}

	if *timestamp == 0 {
		return errors.New("a positive timestamp is required")
	}

	if *timestamp > 253402300799 {
		return errors.New("timestamp exceeds supported calendar range")
	}

	if *output == "" {
		return errors.New("output file is required")
	}

	if *timestamp%block.MinimumBlockInterval != 0 {
		return fmt.Errorf(
			"timestamp must be a multiple of %d",
			block.MinimumBlockInterval,
		)
	}

	id, err := networkID()
	if err != nil {
		return err
	}

	key, err := identity.GenerateKey()
	if err != nil {
		return fmt.Errorf("generate signing key: %w", err)
	}

	b, err := genesis.CreateGenesisBlock(id, *timestamp, key)
	if err != nil {
		return fmt.Errorf("create genesis block: %w", err)
	}

	raw, err := b.MarshalBinary()
	if err != nil {
		return fmt.Errorf("serialize genesis block: %w", err)
	}

	if len(raw) != genesis.BlockSize {
		return fmt.Errorf(
			"invalid genesis size: got %d, want %d",
			len(raw),
			genesis.BlockSize,
		)
	}

	cfg, err := newNetwork(id, b.Hash)
	if err != nil {
		return fmt.Errorf("create network configuration: %w", err)
	}

	if _, err := genesis.InitializeGenesisState(cfg, raw); err != nil {
		return fmt.Errorf("validate generated genesis: %w", err)
	}

	if err := writeGenesis(*output, raw); err != nil {
		return err
	}

	fmt.Println("Genesis block successfully created.")
	fmt.Println()

	printGenesis(b, id, len(raw))

	fmt.Println()
	fmt.Println("Output:", *output)
	fmt.Println()
	fmt.Printf("Set the following constant in internal/networks/%s.go:\n", networkName)
	fmt.Println()
	fmt.Printf("%s = \"%x\"\n", hashConstant, b.Hash)

	return nil
}

func verify(args []string) error {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)

	network := flags.String("network", "", "Network name")
	input := flags.String("input", "", "Genesis input file")

	if err := flags.Parse(args); err != nil {
		return err
	}

	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}

	if *network != networkName {
		return fmt.Errorf("this binary only supports %s", networkName)
	}

	if *input == "" {
		return errors.New("input file is required")
	}

	cfg, err := configuredNetwork()
	if err != nil {
		return err
	}

	raw, err := readGenesis(*input)
	if err != nil {
		return err
	}

	if _, err := genesis.InitializeGenesisState(cfg, raw); err != nil {
		return fmt.Errorf("invalid genesis block: %w", err)
	}

	var b block.Block

	if err := b.UnmarshalBinary(raw); err != nil {
		return fmt.Errorf("decode genesis block: %w", err)
	}

	fmt.Println("Genesis block successfully verified.")
	fmt.Println()

	printGenesis(&b, cfg.ChainID, len(raw))

	return nil
}

func writeGenesis(path string, raw []byte) error {
	file, err := os.OpenFile(
		path,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0644,
	)
	if err != nil {
		return fmt.Errorf("create genesis file: %w", err)
	}

	success := false

	defer func() {
		if !success {
			file.Close()
			os.Remove(path)
		}
	}()

	if _, err := file.Write(raw); err != nil {
		return fmt.Errorf("write genesis file: %w", err)
	}

	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync genesis file: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close genesis file: %w", err)
	}

	saved, err := readGenesis(path)
	if err != nil {
		return err
	}

	if !bytes.Equal(saved, raw) {
		return errors.New("saved genesis does not match generated bytes")
	}

	success = true

	return nil
}

func readGenesis(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open genesis file: %w", err)
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, int64(genesis.BlockSize)+1))
	if err != nil {
		return nil, fmt.Errorf("read genesis file: %w", err)
	}

	if len(raw) != genesis.BlockSize {
		return nil, fmt.Errorf(
			"invalid genesis size: got %d, want %d",
			len(raw),
			genesis.BlockSize,
		)
	}

	return raw, nil
}

func printGenesis(b *block.Block, id block.ChainID, size int) {
	fmt.Printf("Network:                %s\n", networkName)
	fmt.Printf("Chain ID:               %x\n", id)
	fmt.Printf("Genesis block hash:     %x\n", b.Hash)
	fmt.Printf("Merkle root:            %x\n", b.Header.MerkleRoot)
	fmt.Printf("Height:                 %d\n", b.Header.Height)
	fmt.Printf("Timestamp:              %d\n", b.Header.Timestamp)
	fmt.Printf("Activation timestamp:   %d\n", b.Header.ActivationTimestamp)
	fmt.Printf("Launch UTC:             %s\n", time.Unix(int64(b.Header.Timestamp), 0).UTC().Format(time.RFC3339))
	fmt.Printf("Transaction count:      %d\n", b.Header.TransactionCount)
	fmt.Printf("Total supply:           %d.%0*d GLB\n", genesis.TotalAmount/monetary.UnitsPerCoin, monetary.DecimalPlaces, genesis.TotalAmount%monetary.UnitsPerCoin)
	fmt.Printf("Amount per issuance:    %d.%0*d GLB\n", genesis.InitialAmount/monetary.UnitsPerCoin, monetary.DecimalPlaces, genesis.InitialAmount%monetary.UnitsPerCoin)
	fmt.Printf("Block size:             %d bytes\n", size)
	fmt.Printf("Signature:              Valid\n")
}
