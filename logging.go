package node

import "log/slog"

// discard receives the messages of a node without a logger.
var discard = slog.New(slog.DiscardHandler)
