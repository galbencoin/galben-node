# Galben Node · Hoja de ruta

**Estado a 24 de diciembre de 2026** · Protocolo v0.1

`galben.org/node` es la biblioteca Go que implementa la lógica del nodo de Galben. Las fases 1 a 5 permiten validar y mantener una cadena local. El siguiente paso es conectar los nodos por P2P. La API pública permitirá integrar la biblioteca en otros proyectos de Go.

## Desarrollo realizado

### 1. Fundamentos independientes · 01–07

- [x] Conversión entre GLB y unidades mínimas, aritmética entera y control de desbordamientos.
- [x] Codificación binaria de campos, estructuras de bloque y funciones SHA3-384 y SHA3-512.
- [x] Reglas de tiempo y activación de bloques. Configuración separada para pruebas y producción.

### 2. Identidad, transacciones y bloques · 08–17

- [x] Generación de claves, firmas ML-DSA-87 y derivación y validación de direcciones.
- [x] Construcción, serialización y validación básica de los siete tipos de transacción de la versión 1.
- [x] Cálculo de comisiones e identificadores y verificación de autorizaciones.
- [x] Cabeceras, enlace entre bloques, árbol de Merkle y firma del productor.

### 3. Política monetaria y consenso · 18–23

- [x] Cálculo del subsidio base y ajuste según las comisiones históricas.
- [x] Generación y verificación de la prueba ASR y cálculo del depósito PoS exigido.
- [x] Cálculo de dificultad, objetivo PoW, trabajo por bloque y trabajo acumulado.

### 4. Estado y validación local · 24–29

- [x] Creación y validación del génesis e inicialización del estado de cada rama.
- [x] Gestión de saldos, reservas del génesis, depósitos, recompensas y suministro monetario.
- [x] Validación de firmas, vigencia e historial temporal de las operaciones.
- [x] Liquidación conjunta de las transacciones de un bloque, incluida la financiación entre operaciones del mismo bloque.
- [x] Validación completa de bloques y gestión de candidatos pendientes de activación.

### 5. Cadena, almacenamiento y producción de bloques · 30–35

- [x] **30 · Selección de cadena.** Se compara el trabajo acumulado y después la altura. En caso de empate se conserva la rama activa.
- [x] **31 · Persistencia.** Pebble guarda el estado y los índices. Los bloques y los datos de reversión se almacenan en archivos. Los índices por transacción y dirección son opcionales.
- [x] **32 · Recuperación y reorganización.** El nodo reconstruye el estado desde el antecesor común, valida la alternativa y cambia de rama de forma atómica.
- [x] **33 · Mempool.** Las operaciones se conservan en memoria, se priorizan por comisión total y antigüedad y se reevalúan al cambiar la punta.
- [x] **34 · Producción de bloques.** Go prepara el candidato, entrega la cabecera sin el nonce al minero externo y comprueba el nonce recibido antes de firmar y validar el bloque.
- [x] **35 · Poda.** El nodo libera espacio en segundo plano y conserva las cabeceras completas. El límite local de cuatro bloques para conservar cuerpos alternativos permite reorganizaciones más profundas si se recuperan los datos necesarios.

La poda se configura con `GALBEN_PRUNE_GIB`. El valor `0` la desactiva y el mínimo para activarla es `5` GiB. El presupuesto se aplica a los bloques históricos y a los datos de reversión. El estado activo también se mantiene en memoria.

## Pendiente

### Ajuste de la fase 5

- [ ] **33 ·** Adaptar `TestQuotaEvictionAndOrder` a `PendingFundingPercent = 100`.

### 6. Red P2P · 36–41

Ya están definidas las constantes del protocolo P2P.

- [ ] **36 ·** Mensajes y límites.
- [ ] **37 ·** Conexiones, bootstrap y Kademlia.
- [ ] **38 ·** Protección frente a mensajes inválidos.
- [ ] **39 ·** Sincronización de la cadena.
- [ ] **40 ·** Propagación y sincronización del mempool.
- [ ] **41 ·** Reconstrucción de bloques compactos.

### 7. API pública e integración · 42–43

- [ ] **42 ·** API pública de Go y eventos.
- [ ] **43 ·** Pruebas entre nodos y con el minero Rust.

### Antes del lanzamiento

- [ ] Fijar `chainId` y calibrar la dificultad.
- [ ] Configurar los nodos bootstrap.
- [ ] Distribuir el génesis original y su hash.

## Fuera del alcance de la biblioteca

Minería CPU, gestión de carteras, ejecutables, interfaces gráficas, CLI y servidores REST o RPC.
