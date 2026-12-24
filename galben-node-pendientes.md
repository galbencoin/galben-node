# Galben Node · Módulos pendientes

Plan de desarrollo para `galben.org/node` según el README y la especificación v0.1. El punto de partida son las constantes, la representación binaria de `monetary.Amount`, `Recipient` y las nueve estructuras de transacción ya creadas.

El orden prioriza los módulos que pueden probarse de forma independiente. A igualdad de dependencias, se propone empezar por el más sencillo. Los números entre paréntesis indican los requisitos principales. Las rutas son sugerencias de organización interna. Una dependencia funcional no implica necesariamente un import de Go.

## 1. Fundamentos independientes

- [ ] **01 · Conversión de importes** — Baja · `internal/monetary`. Convertir texto GLB a unidades mínimas y viceversa. Rechazar fracciones no representables y valores fuera de uint128.
- [ ] **02 · Codificación binaria común** — Baja · `internal/protocol`. Leer y escribir enteros big-endian y campos de tamaño fijo. Detectar datos truncados y sobrantes.
- [ ] **03 · Funciones hash** — Baja · `internal/crypto`. Integrar SHA3-384 y SHA3-512 y comprobar resultados con vectores conocidos.
- [ ] **04 · Estructuras de bloque** — Baja · `internal/block`. Definir cabecera, cuerpo ordenado con los nueve tipos de transacción, identificador y firma.
- [ ] **05 · Reglas temporales** — Baja · `internal/protocol`. Calcular la activación, comprobar intervalos y limitar el adelanto del reloj. Separar el caso génesis.
- [ ] **06 · Configuración de red** — Baja · `internal/protocol`. Representar los parámetros de consenso, el identificador de red y el hash esperado del génesis. Separar pruebas y producción.
- [ ] **07 · Aritmética monetaria** — Media · `internal/monetary`. Comparar, sumar, restar y aplicar fracciones enteras. Detectar desbordamientos y conservar precisión en acumulados.

## 2. Identidad, transacciones y bloques

- [ ] **08 · Direcciones** (03) — Baja · `internal/identity`. Derivar la dirección, codificar y decodificar `glb1`, comprobar el checksum y rechazar la dirección nula.
- [ ] **09 · Comisiones** (07) — Baja · `internal/transaction`. Comprobar los límites individuales y sumar las comisiones de transferencias y depósitos.
- [ ] **10 · Cabeceras y hash de bloque** (02, 03, 04) — Baja · `internal/block`. Codificar y decodificar la cabecera de 2.941 bytes y calcular su hash.
- [ ] **11 · Enlace de la cadena** (06, 10) — Baja · `internal/chain`. Verificar el origen, las alturas consecutivas y los hashes de los padres según el apartado 8.
- [ ] **12 · Claves y firmas** (06) — Media · `internal/identity`. Integrar ML-DSA-87, generación de claves, firma y verificación con los contextos del protocolo.
- [ ] **13 · Serialización de transacciones** (02) — Media · `internal/transaction`. Implementar los nueve formatos en ambos sentidos. Comprobar el número de destinatarios antes de reservar memoria.
- [ ] **14 · Construcción y validación básica** (05, 08, 09, 13) — Media · `internal/transaction`. Construir operaciones y comprobar versión, tipo, campos, importes, destinos y tiempos sin consultar saldos.
- [ ] **15 · Identificadores y autorizaciones** (03, 06, 12, 13) — Media · `internal/transaction`. Calcular cada hash según su tipo. Preparar y verificar firmas de transferencias y depósitos con el contexto correspondiente.
- [ ] **16 · Árbol de Merkle** (03, 13, 15) — Media · `internal/block`. Construir las hojas en orden, combinar nodos y comprobar la raíz según el apartado 5.4.
- [ ] **17 · Formato y firma del bloque** (10, 12, 13) — Media · `internal/block`. Serializar y leer bloques completos. Verificar orden, cantidad, tamaño y firma del productor.

## 3. Política monetaria y consenso

Estas funciones pueden probarse con historiales sintéticos antes de disponer de almacenamiento o red.

- [ ] **18 · Subsidio base** (07) — Baja · `internal/monetary`. Aplicar las reducciones por altura y el mínimo permanente.
- [ ] **19 · Depósito exigido por PoS** (07, 18) — Baja · `internal/poas/pos`. Calcular el importe exigido y la altura de liberación. Probar las alturas 10 y 11.
- [ ] **20 · Trabajo individual y acumulado** (02, 04) — Media · `internal/chain`. Calcular el trabajo desde el objetivo, acumularlo por rama y tratar el génesis por separado.
- [ ] **21 · Ajuste histórico del subsidio** (09, 18) — Media · `internal/monetary`. Calcular la mediana de 2.016 bloques ordinarios, el descuento limitado y el subsidio efectivo.
- [ ] **22 · Prueba ASR** (03, 06, 10) — Media · `internal/poas/asr`. Determinar la secuencia de antecesores, calcular los retos y verificar la prueba de actividad.
- [ ] **23 · Dificultad y objetivo PoW** (06, 09, 10) — Alta · `internal/poas/pow`. Implementar el logaritmo en punto fijo, el ajuste por comisiones, los límites del objetivo y la verificación del hash.

## 4. Estado y validación local

- [ ] **24 · Estado por rama** (07, 08) — Media · `internal/state`. Representar saldos, claves registradas, historiales temporales, depósitos, recompensas y reservas del génesis. Preparar cambios reversibles.
- [ ] **25 · Bloque génesis** (06, 14–17, 24) — Media · `internal/genesis`. Construirlo únicamente por petición explícita, verificar el original e inicializar las diez emisiones. Detener el arranque si falta o falla la verificación.
- [ ] **26 · Maduración y suministro** (19, 21, 24, 25) — Media · `internal/state`. Liberar fondos a la altura correspondiente y contabilizar emisión, reservas, depósitos y circulación.
- [ ] **27 · Validación contextual de transacciones** (14, 15, 24–26) — Alta · `internal/transaction` e `internal/state`. Resolver claves, duplicados, historiales, autorizaciones PoS y retiradas del génesis según la rama del padre.
- [ ] **28 · Aplicación conjunta del bloque** (19, 21, 26, 27) — Alta · `internal/state`. Agrupar cargos y abonos por dirección, verificar depósitos y pagos obligatorios y conservar la masa monetaria. Descartar todos los cambios si falla una operación.
- [ ] **29 · Validación completa del bloque** (05, 16, 17, 22, 23, 28) — Alta · `internal/block` e `internal/poas`. Coordinar las comprobaciones del apartado 5.10 y gestionar candidatos pendientes de activación.

## 5. Cadena, almacenamiento y producción de bloques

- [ ] **30 · Selección de la cadena principal** (11, 20, 29) — Media · `internal/chain`. Comparar ramas elegibles por trabajo acumulado, altura y reglas de desempate.
- [ ] **31 · Persistencia e índices** (13, 17, 24) — Alta · `internal/storage`. Guardar bloques, transacciones, ramas, estado y cambios reversibles. Permitir consultas por hash, altura y dirección.
- [ ] **32 · Recuperación y reorganización** (30, 31) — Alta · `internal/chain` e `internal/storage`. Localizar el antecesor común, validar la alternativa, sustituir la rama de forma atómica y recuperar el estado tras interrupciones.
- [ ] **33 · Mempool local** (27, 32) — Media · `internal/mempool`. Admitir, deduplicar y reevaluar operaciones tras bloques y reorganizaciones. Conservar el orden local de recepción.
- [ ] **34 · Bloques candidatos y recepción del trabajo minado** (29, 33) — Alta · `internal/block`. Priorizar por comisión total y después por antigüedad, respetar dependencias y límites, entregar el candidato al minero externo y comprobar el resultado antes de difundirlo. La prioridad es local.
- [ ] **35 · Poda opcional** (31, 32) — Alta · `internal/storage`. Definir los datos conservados y cómo recuperar antecedentes necesarios para validar ramas antiguas. Puede aplazarse hasta disponer de un nodo con historial completo.

## 6. Red P2P

- [ ] **36 · Mensajes y límites** (02, 10, 13, 17, 20) — Media · `internal/p2p`. Codificar y decodificar los 14 mensajes, sus errores, identificadores cortos, tamaños y páginas.
- [ ] **37 · Conexiones y descubrimiento** (06, 36) — Media · `internal/p2p`. Integrar libp2p, QUIC, TCP, nodos bootstrap, Kademlia DHT e intercambio de estado. Rechazar redes incompatibles.
- [ ] **38 · Protección frente a mensajes inválidos** (36, 37) — Media · `internal/p2p`. Limitar solicitudes y recursos, gestionar errores, desconexiones y bloqueos temporales.
- [ ] **39 · Sincronización de la cadena** (32, 38) — Alta · `internal/p2p`. Intercambiar localizadores, cabeceras y bloques, validar ramas y actualizar la cadena activa.
- [ ] **40 · Propagación y sincronización del mempool** (33, 39) — Media · `internal/p2p`. Difundir transacciones por GossipSub, paginar identificadores y solicitar las operaciones ausentes.
- [ ] **41 · Bloques compactos** (29, 34, 39, 40) — Alta · `internal/p2p`. Implementar modos mixto y abreviado, reconstrucción, solicitudes por posición, colisiones y vencimiento de la prioridad provisional.

## 7. API pública e integración

- [ ] **42 · API pública de Go** (24, 31–34, 37–41) — Media · `galben.org/node`. Exponer configuración, inicio y cierre, consultas, envío de transacciones, candidatos, recepción de bloques minados y eventos. Las consultas locales pueden exponerse desde el módulo 31.
- [ ] **43 · Pruebas de integración** (42) — Alta · Ejecutar varios nodos con una red de prueba. Verificar arranque, sincronización, bifurcaciones, reorganizaciones, reconstrucción compacta y recuperación tras reinicio.

## Criterios de desarrollo

- Incluir pruebas unitarias con cada módulo. Para formatos binarios, verificar bytes exactos y entradas inválidas además de la ida y vuelta.
- Antes del lanzamiento, fijar `chainId`, calibrar `baseDifficulty` y `difficultyGrowthInterval`, configurar los nodos bootstrap y distribuir el génesis original con su `genesisBlockHash`.
- Quedan fuera de esta biblioteca la minería CPU, la gestión de wallets, los ejecutables, las interfaces gráficas y de línea de comandos y los servidores REST o RPC.
