# Galben Node

## 1. Objetivo

`galben.org/node` es una biblioteca desarrollada en Go que implementa la lógica del nodo de Galben.

Proporciona una API pública de Go para que otros proyectos puedan incorporar sus funcionalidades mediante una dependencia en su `go.mod`.

## 2. Componentes

### 2.1. Núcleo común

- Constantes del protocolo.
- Representación monetaria.
- Tipos de datos.
- Serialización y deserialización.
- Funciones criptográficas.
- Claves, firmas y direcciones.

### 2.2. Consenso PoAS

- ASR (Active Seniority Requirement).
- PoS (Proof of Stake).
- PoW (Proof of Work).
- Cálculo de dificultad.
- Cálculo del objetivo de minería.
- Verificación de pruebas de consenso.

### 2.3. Transacciones

- Construcción de transacciones.
- Validación de transacciones.
- Verificación de firmas.
- Cálculo de comisiones.
- Gestión del mempool.

### 2.4. Bloques

- Construcción de bloques candidatos.
- Validación de bloques.
- Cálculo de hashes.
- Árbol de Merkle.
- Bloque génesis.

### 2.5. Blockchain

- Validación de la cadena.
- Selección de la cadena principal.
- Gestión de bifurcaciones.
- Reorganización de la cadena.
- Cálculo del trabajo acumulado.

### 2.6. Estado y política monetaria

- Gestión de saldos.
- Gestión de depósitos.
- Maduración de recompensas.
- Emisión monetaria.
- Cálculo de subsidios.
- Ajustes históricos de subsidios.

### 2.7. Almacenamiento

- Persistencia de bloques.
- Persistencia de transacciones.
- Persistencia del estado de la cadena.
- Indexación y consultas.
- Recuperación del estado.
- Poda de datos (pruning).

### 2.8. Red P2P

- Gestión de conexiones.
- Descubrimiento de nodos.
- Bootstrap nodes.
- Kademlia DHT.
- Protocolo de comunicación.
- Propagación de bloques y transacciones.
- Sincronización de la blockchain.
- Sincronización del mempool.

### 2.9. API pública

- Inicialización y cierre del nodo.
- Configuración del nodo.
- Consultas del estado de la blockchain.
- Consultas de bloques y transacciones.
- Consultas de saldos.
- Envío de transacciones.
- Obtención de bloques candidatos.
- Recepción de bloques minados.
- Suscripción a eventos.

## 3. Arquitectura

La implementación interna estará organizada bajo `internal/`.

Los proyectos externos accederán exclusivamente a las funcionalidades expuestas mediante la API pública de Go.

## 4. Exclusiones

- Ejecutables independientes.
- Minería CPU.
- Gestión de wallets.
- Interfaces gráficas.
- Interfaces de línea de comandos.
- Servidores REST.
- Servidores RPC.