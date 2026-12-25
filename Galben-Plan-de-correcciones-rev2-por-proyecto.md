# Galben Node · Plan de correcciones de la revisión 2 por repositorio

**27 tareas · 4 fases · 29 módulos en `galben-libs/`**

## 0. Localizar cada archivo

**Todas las rutas de trabajo parten de `~/dev/galben/galben-libs/`**, independientemente de dónde se guarde el Markdown. Por ejemplo, `./galben-validation/pending.go` corresponde al archivo `pending.go` del proyecto `galben-validation`.

Cada cabecera enumera los proyectos afectados por la implementación o las pruebas. Los repositorios que solo aportan definiciones de consulta aparecen en la tabla como **Referencia**.

**Atención a los nombres repetidos.** En A01, `./galben-validation/pending.go` gestiona las entradas de la cola y `./galben-ledger/pending.go` coordina el procesamiento de sus padres. Del mismo modo, `./galben-p2p-sync/headers.go` gestiona las cabeceras y `./galben-p2p-service/sync.go` dirige la sincronización. El nombre de la carpeta distingue el repositorio responsable.

### Punto de partida y comprobaciones previas

1. La revisión técnica original se hizo sobre `Galben-Node-0.1-rev2.zip`. Su SHA-256 es `ff23b25f2da47f31bcc33f201eaa0711cfecebcf26ecfce73af7d4cc4e64541d`. La compilación y las pruebas de 28 paquetes corresponden a ese ZIP.
2. La distribución de archivos de esta edición procede del árbol facilitado. Antes de implementar una tarea, localizar sus funciones en los repositorios actuales y reproducir el comportamiento. El árbol permite verificar nombres y rutas, pero no confirma que siga existiendo cada problema.
3. Registrar la revisión de cada repositorio afectado y comprobar los módulos incluidos en `./go.work`. Usar los identificadores declarados en cada `go.mod` para las importaciones. El nombre de la carpeta solo describe la ubicación en disco.
4. Mantener los datos del nodo fuera de los repositorios. Emplear directorios temporales en las pruebas de poda y recuperación. Hacer una copia de los datos antes de probar cualquier cambio de persistencia.
5. El árbol de `galben-storage-disk` ya carece de `snapshot.go`. Si una copia local contiene ese archivo o referencias a `SnapshotCount`, comparar su procedencia antes de cambiar la configuración. Evitar mezclar extracciones antiguas con los módulos actuales.

## Cómo usar el plan

- [Índice por repositorio](#indice-repos)
- [A · Funcionamiento y recuperación](#fase-a)
- [B · Concurrencia y robustez](#fase-b)
- [C · Rendimiento](#fase-c)
- [D · Mantenimiento y verificación](#fase-d)
- [Comandos para los módulos](#pruebas-modulos)


| Fase | Tareas | Resultado esperado |
|---|---|---|
| A · Funcionamiento y recuperación | A01–A08 | Conservar progreso y datos recuperables al faltar recursos |
| B · Concurrencia y robustez | B01–B07 | Coordinar trabajos, cerrar ordenadamente y tratar escrituras inciertas |
| C · Rendimiento | C01–C08 | Reducir contención y trabajo repetido con mediciones comparables |
| D · Mantenimiento | D01–D04 | Facilitar diagnóstico, pruebas y entregas reproducibles |

Cada tarea indica dónde intervenir, qué ocurre, cómo hacerlo y qué resultado exigir. Las filas de **Código** señalan dónde revisar la implementación. Las de **Prueba** indican archivos existentes donde ampliar la cobertura. Las de **Referencia** permiten consultar definiciones sin presuponer que deban editarse. La tabla de correspondencia al final relaciona los dos informes con estas tareas. Los identificadores A01–D04 pertenecen exclusivamente a este plan.

**Prioridad alta** indica un problema de progreso, persistencia o recuperación. **Media** indica un fallo acotado o una mejora operativa. **Medir primero** requiere demostrar el coste antes de ampliar la complejidad. **Mantenimiento** agrupa cambios pequeños y comprobables.

### Límites de la revisión

- Conservar el consenso, los formatos de bloque y transacción, las reglas de activación, la selección por trabajo y el desempate vigente. Las condiciones locales de espera o caducidad nunca convierten un bloque en inválido por consenso.
- Conservar las cabeceras en memoria, el árbol inmutable, la recuperación mediante Undo o desde el génesis y las listas de arranque vacías durante el desarrollo.
- Mantener retirados los snapshots históricos. `Pool.Snapshot()` y `Active.Snapshot()` son consultas de memoria. Preservar los archivos heredados del usuario.
- Dejar fuera el punto 06 sobre consumo real de memoria. Conservar la política actual de financiación pendiente del 100 % hasta que se tome otra decisión.
- Mantener el código y los mensajes internos en inglés, así como los nombres y el formato existentes. Evitar refactorizaciones ajenas a la tarea.
- Cualquier cambio del formato privado de disco debe documentar compatibilidad, migración, recuperación y vuelta atrás antes de aprobarse.

### Orden práctico de implementación

1. **Preparar las pruebas de D04 desde el inicio.** Registrar el comportamiento actual y aislar cada escenario antes de cambiarlo.
2. **Resolver las dependencias de persistencia.** Empezar con B07 y B04. Después abordar A01, B03, A05 y A06. La cola y el almacenamiento deben acordar quién conserva cada candidato.
3. **Garantizar progreso.** Implementar A03 antes de A04. Coordinar B01, A07 y A02 para que los reintentos informen del estado correcto. Completar A08 y B02, B05 y B06.
4. **Medir y optimizar.** Tomar la referencia de C08 antes de C02. Separar C01 de C06 y C03 de C07 para poder atribuir los resultados. Completar C04 y C05.
5. **Cerrar la revisión.** Aplicar D01–D03 en los componentes afectados y repetir D04 en una copia limpia de los repositorios coordinados.

<a id="indice-repos"></a>

## Índice por repositorio

Estas carpetas contienen los archivos señalados en las tareas, incluidas pruebas y referencias. Cada identificador lleva a su ficha. Los demás módulos del árbol participan en la comprobación de integración cuando figuran en `go.work`.

| Carpeta desde `galben-libs/` | Tareas relacionadas |
|---|---|
| `./galben-block/` | [D02](#d02) |
| `./galben-config/` | [A07](#a07), [D02](#d02), [D03](#d03) |
| `./galben-identity/` | [D03](#d03) |
| `./galben-ledger/` | [A01](#a01), [A02](#a02), [A03](#a03), [A04](#a04), [A05](#a05), [A06](#a06), [A07](#a07), [A08](#a08), [B03](#b03), [B04](#b04), [B07](#b07), [C01](#c01), [C02](#c02), [C03](#c03), [C04](#c04), [C05](#c05), [C07](#c07), [D01](#d01), [D03](#d03), [D04](#d04) |
| `./galben-mempool/` | [A08](#a08), [C01](#c01), [C06](#c06), [C08](#c08) |
| `./galben-mining/` | [C02](#c02), [C08](#c08), [D03](#d03) |
| `./galben-p2p-discovery/` | [B06](#b06) |
| `./galben-p2p-gossip/` | [B05](#b05) |
| `./galben-p2p-service/` | [A02](#a02), [A07](#a07), [B01](#b01), [B02](#b02), [B04](#b04), [B05](#b05), [C03](#c03), [C04](#c04), [C07](#c07), [D01](#d01), [D02](#d02), [D04](#d04) |
| `./galben-p2p-sync/` | [D01](#d01) |
| `./galben-storage-blockfile/` | [A04](#a04), [C07](#c07) |
| `./galben-storage-disk/` | [A03](#a03), [A04](#a04), [A05](#a05), [A06](#a06), [B07](#b07), [C03](#c03), [C04](#c04), [C05](#c05), [C07](#c07), [D03](#d03), [D04](#d04) |
| `./galben-validation/` | [A01](#a01), [A05](#a05), [A06](#a06), [B03](#b03), [C01](#c01), [C03](#c03), [D04](#d04) |

<a id="fase-a"></a>

## Fase A · Funcionamiento y recuperación

<a id="a01"></a>

### A01 · Caducar bloques demasiado adelantados — `galben-ledger`, `galben-validation`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-validation` | `pending.go` | `./galben-validation/pending.go` |
| Código | `galben-validation` | `validator.go` | `./galben-validation/validator.go` |
| Código | `galben-ledger` | `pending.go` | `./galben-ledger/pending.go` |
| Prueba | `galben-validation` | `pending_test.go` | `./galben-validation/pending_test.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |

**Qué ocurre**

Las entradas de `DeferContext` caducan a los 15 minutos. Las que llegan a `submit` con `PendingValidation` se guardan en `future` sin vencimiento. Una fecha muy lejana puede ocupar una plaza durante mucho tiempo.

**Cómo corregirlo**

1. Distinguir los motivos de espera. Conservar el reloj de red para decidir cuándo validar y el tiempo monotónico local para medir la permanencia.
2. Asignar un vencimiento al primer ingreso por adelanto. Como punto de partida, ensayar los mismos 15 minutos de los huérfanos. Un duplicado o un reintento no debe renovar el plazo.
3. En `Sweep`, retirar solo las entradas vencidas que nadie esté procesando. Descontar sus bytes una vez y limpiar el reintento del padre cuando ya no queden hijos.
4. Mantener separadas las entradas `PendingActivation` ya validadas. Al vencer una entrada futura se permite recibirla de nuevo más adelante.

**Prueba de aceptación**

Usar dos relojes controlados. Probar justo antes y al vencer, una promoción simultánea y un retroceso del reloj de red. Verificar `Stats`, la recuperación de la plaza y la activación ordinaria.

<a id="a02"></a>

### A02 · Separar el progreso local de las ramas remotas pendientes — `galben-ledger`, `galben-p2p-service`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-service` | `sync.go` | `./galben-p2p-service/sync.go` |
| Código | `galben-p2p-service` | `service.go` | `./galben-p2p-service/service.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |

**Qué ocurre**

`synchronize` vuelve a comprobar cada punta distinta. Una rama que no puede resolverse puede mantener `SyncingHeaders` aunque las demás fuentes coincidan. El estado actual no explica qué falta.

**Cómo corregirlo**

1. Registrar por punta la última altura validada, la dependencia pendiente, el último error, las fuentes probadas y el próximo reintento. Limitar el número y la vida de estos registros.
2. Distinguir entre una punta anunciada, una rama comprobada que pierde la comparación y una rama todavía pendiente. Usar la clasificación local de `Ledger.Compare` para decidir qué cadena gana.
3. Separar el estado de la cadena local de las incidencias remotas. Si existe trabajo local de activación o una rama mejor comprobada pendiente, conservar el estado de sincronización. Si solo quedan anuncios sin verificar, mostrar explícitamente cobertura parcial.
4. Reintentar con espera creciente y reactivar al aparecer una fuente nueva. Mantener `Offline` sin conexiones. Revisar qué consumidores dependen de `Synced` antes de cambiar su significado.

**Prueba de aceptación**

Simular dos fuentes con la punta local y otra sin datos disponibles. El diagnóstico debe señalar la rama pendiente. Al recuperar los datos, comparar una rama perdedora, un empate y una ganadora. Ningún anuncio por sí solo debe cambiar la punta.

<a id="a03"></a>

### A03 · Garantizar que la poda avance bajo carga — `galben-ledger`, `galben-storage-disk`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-ledger` | `ledger.go` | `./galben-ledger/ledger.go` |
| Código | `galben-storage-disk` | `prune.go` | `./galben-storage-disk/prune.go` |
| Prueba | `galben-storage-disk` | `prune_test.go` | `./galben-storage-disk/prune_test.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |

**Qué ocurre**

`maintain` cede cuando hay actividad. La poda también puede interrumpirse antes de publicar una eliminación. Con trabajo sostenido puede repetirse la preparación sin liberar espacio.

**Cómo corregirlo**

1. Medir antigüedad del trabajo pendiente, interrupciones y último avance efectivo. Contar bloques retirados y segmentos realmente liberados por separado.
2. Dividir selección, eliminación y compactación en unidades acotadas. Guardar un cursor de continuación y volver a comprobar la generación, la punta y las protecciones antes de actuar.
3. Cuando se acumulen aplazamientos, reservar una unidad corta de mantenimiento en un punto seguro. Liberar los bloqueos entre unidades y conservar la marca de trabajo pendiente mientras falte limpieza.
4. Si todos los registros están protegidos, informar del motivo y esperar un cambio. Evitar una espera activa o forzar eliminaciones.

**Prueba de aceptación**

Usar una cuota pequeña, mantener altas y lecturas constantes y comprobar avances dentro del presupuesto elegido. Interrumpir a mitad de compactación, reabrir y auditar los registros supervivientes.

<a id="a04"></a>

### A04 · Responder al espacio físico insuficiente — `galben-ledger`, `galben-storage-blockfile`, `galben-storage-disk`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-storage-disk` | `store.go` | `./galben-storage-disk/store.go` |
| Código | `galben-storage-disk` | `prune.go` | `./galben-storage-disk/prune.go` |
| Código | `galben-storage-blockfile` | `files.go` | `./galben-storage-blockfile/files.go` |
| Código | `galben-ledger` | `ledger.go` | `./galben-ledger/ledger.go` |
| Prueba | `galben-storage-disk` | `prune_test.go` | `./galben-storage-disk/prune_test.go` |
| Prueba | `galben-storage-blockfile` | `files_test.go` | `./galben-storage-blockfile/files_test.go` |

**Qué ocurre**

`checkSpace` puede detener una escritura antes de alcanzar `PruneGiB`. Por ejemplo, con 80 GiB de historial y cuota de 100 GiB, otros archivos pueden haber agotado el margen libre.

**Cómo corregirlo**

1. Con la poda activada, combinar la presión por cuota con el espacio libre real del volumen. Mantener la protección de escritura de `MinFreeDiskGiB` y considerar los bytes de la siguiente operación.
2. Programar mantenimiento al detectar falta de espacio aunque `dirty` estuviera desactivado. Separar los umbrales de entrada y salida para evitar interrupciones repetidas.
3. Liberar primero segmentos vacíos o recuperables con poco espacio temporal. Calcular si cabe una compactación antes de iniciarla y volver a medir el volumen tras cada unidad.
4. Con `PruneGiB` a cero conservar el historial activo. Si no se puede liberar espacio suficiente, devolver un diagnóstico claro y mantener la última punta confirmada.

**Prueba de aceptación**

Simular el volumen con una función de espacio disponible controlada. Probar cuota sin agotar, modo archivo, todo protegido y espacio insuficiente para compactar. Tras liberar espacio, el siguiente intento debe poder continuar.

<a id="a05"></a>

### A05 · Proteger el historial de candidatos ya validados — `galben-ledger`, `galben-storage-disk`, `galben-validation`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-validation` | `pending.go` | `./galben-validation/pending.go` |
| Código | `galben-ledger` | `pending.go` | `./galben-ledger/pending.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Código | `galben-storage-disk` | `prune.go` | `./galben-storage-disk/prune.go` |
| Prueba | `galben-ledger` | `history_test.go` | `./galben-ledger/history_test.go` |
| Prueba | `galben-storage-disk` | `prune_test.go` | `./galben-storage-disk/prune_test.go` |

**Qué ocurre**

La poda protege las intenciones persistentes de `s.intents`. Un candidato en memoria que espera activación puede depender de otra rama que todavía no esté protegida.

**Cómo corregirlo**

1. Al admitir un candidato validado que espera activación, identificar su padre, el ancestro común y el tramo de reversión necesario. Coordinar el alta con la poda para evitar un intervalo sin protección.
2. Reutilizar la lógica de protección de las intenciones persistentes. Contar referencias compartidas y acotar las reservas a candidatos admitidos. Evitar fijar historial por anuncios o tramas sin validar.
3. Transferir la protección al registro durable en el momento del guardado. Liberarla al confirmar, descartar definitivamente o cerrar. Mantenerla durante un fallo temporal de escritura.
4. Si el historial ya falta, conservar la punta confirmada y solicitar la dependencia mediante A07. Evitar prometer que una reserva reconstruye datos ya podados.

**Prueba de aceptación**

Preparar dos candidatos que compartan una rama. Forzar poda antes de activarlos y retirar uno. El otro debe poder activarse sin descarga si todos los datos estaban presentes. Al terminar, la rama debe volver a ser podable.

<a id="a06"></a>

### A06 · Recuperar un bloque local minado antes de su activación — `galben-ledger`, `galben-storage-disk`, `galben-validation`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-ledger` | `ledger.go` | `./galben-ledger/ledger.go` |
| Código | `galben-ledger` | `pending.go` | `./galben-ledger/pending.go` |
| Código | `galben-validation` | `pending.go` | `./galben-validation/pending.go` |
| Código | `galben-storage-disk` | `store.go` | `./galben-storage-disk/store.go` |
| Código | `galben-storage-disk` | `activate.go` | `./galben-storage-disk/activate.go` |
| Prueba | `galben-ledger` | `history_test.go` | `./galben-ledger/history_test.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |
| Prueba | `galben-validation` | `pending_test.go` | `./galben-validation/pending_test.go` |

**Qué ocurre**

`Ledger.Complete` puede devolver `PendingActivation` antes de que exista un registro durable. Un reinicio durante la espera puede perder el resultado de minería local.

**Cómo corregirlo**

1. Limitar la primera implementación a bloques locales íntegramente validados. Revisar si se puede reutilizar `Stage` y la intención `J` sin adelantar la publicación ni alterar la prioridad entre hermanos.
2. Si el orden de recuperación de `J` no conserva la semántica de la cola, crear un registro local de espera separado. Guardar los bytes firmados, el padre y los datos mínimos de orden. Documentar el formato y limitar su ocupación.
3. Confirmar al minero la persistencia solo después de la escritura durable. Si falla, informar del fallo y definir un reintento idempotente por hash. No guardar claves privadas ni estados completos.
4. Al abrir, comprobar identidad de red, padre, tiempo y validez. Volver a la cola normal si aún falta tiempo. Consumir el registro al publicar o resolver definitivamente el candidato y evitar duplicarlo en cada apertura.

**Prueba de aceptación**

Cerrar tras minar, reabrir antes de la activación y otra vez después. Probar reloj atrasado, cambio de punta, hermano de igual trabajo y fallo entre guardado y publicación. El resultado debe coincidir con una ejecución sin reinicio.

<a id="a07"></a>

### A07 · Ampliar la recuperación de cuerpos históricos — `galben-ledger`, `galben-p2p-service`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-service` | `blocks.go` | `./galben-p2p-service/blocks.go` |
| Código | `galben-p2p-service` | `service.go` | `./galben-p2p-service/service.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Referencia | `galben-config` | `p2p.go` | `./galben-config/p2p.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |
| Prueba | `galben-ledger` | `history_test.go` | `./galben-ledger/history_test.go` |

**Qué ocurre**

`fetch` comienza con la lista ordenada de pares. Con tres reintentos se hacen cuatro intentos por llamada. Si el orden permanece estable, una quinta fuente disponible puede quedar fuera en todas las rondas.

**Cómo corregirlo**

1. Obtener la altura desde la cabecera local cuando esté disponible. Priorizar las fuentes cuyo intervalo anunciado incluya esa altura. Tratar `Earliest` como inicio del tramo continuo, pues puede haber cuerpos anteriores aislados.
2. Recordar por dependencia el último proveedor utilizado y avanzar en la siguiente ronda. Evitar repetir una fuente dentro de la misma ronda si quedan otras disponibles.
3. Respetar la concurrencia y los plazos existentes. Distinguir falta de cuerpo, desconexión y error de disco local. Limpiar el turno al resolver o cancelar la dependencia.
4. Cuando aparezca una fuente nueva, despertar la recuperación sin esperar todo el plazo anterior. Conservar `ErrHistoryPending` si todavía faltan datos.

**Prueba de aceptación**

Preparar cinco fuentes ordenadas y hacer que solo la quinta conserve el cuerpo. Con cuatro intentos por ronda, debe alcanzarse en la siguiente. Cancelar a mitad de descarga y comprobar que se liberan los permisos.

<a id="a08"></a>

### A08 · Reintentar reinserciones rechazadas por capacidad — `galben-ledger`, `galben-mempool`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Código | `galben-ledger` | `pending.go` | `./galben-ledger/pending.go` |
| Código | `galben-mempool` | `pool.go` | `./galben-mempool/pool.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |
| Prueba | `galben-mempool` | `pool_test.go` | `./galben-mempool/pool_test.go` |

**Qué ocurre**

`reinsertBlock` cuenta `ResourceLimit` en `Capacity` y puede finalizar con éxito. Al liberarse espacio, esas transacciones del bloque desconectado ya no se reconsideran automáticamente.

**Cómo corregirlo**

1. Clasificar por transacción las admitidas, duplicadas, caducadas, incompatibles y temporalmente rechazadas. `PendingFunding` ya representa una admisión.
2. Guardar únicamente las operaciones pendientes por capacidad en una cola deduplicada y acotada por bytes, cantidad y vigencia. Usar copias propias de los bytes si se necesita independencia de la poda.
3. Reintentar cuando cambie la ocupación o la punta, con espera creciente y un máximo por ciclo. Aplicar la misma política de prioridad de `Pool.Add` y volver a validar contra la vista vigente.
4. Separar contadores de intentos, operaciones únicas y descartes finales. Definir qué pasa cuando se alcanza el límite local. No garantizar recuperación tras reiniciar una mempool volátil.

**Prueba de aceptación**

Desconectar un bloque con dos pagos, dejar espacio para uno y liberarlo después. Deben recuperarse ambos una sola vez. Repetir con un pago caducado, otro ya confirmado y una segunda reorganización.

<a id="fase-b"></a>

## Fase B · Concurrencia y robustez

<a id="b01"></a>

### B01 · Evitar que se pierda una solicitud de sincronización — `galben-p2p-service`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-service` | `service.go` | `./galben-p2p-service/service.go` |
| Código | `galben-p2p-service` | `sync.go` | `./galben-p2p-service/sync.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |

**Qué ocurre**

El trabajador puede consultar `again` justo antes de que el bucle lo active. La petición espera al siguiente evento periódico. Las dos operaciones atómicas por separado no coordinan la transición completa.

**Cómo corregirlo**

1. Asignar al bucle de eventos la propiedad del estado de ejecución y de la petición pendiente. El trabajador comunica su finalización por un canal que también respeta la cancelación.
2. Si llega una petición durante una ejecución, conservar una repetición pendiente. Al terminar, arrancarla una sola vez. Si la petición llega después, arrancar desde reposo.
3. Mantener el procesamiento periódico, las consultas de estado y el cierre independientes. Si `run` rechaza el trabajo, restablecer el estado.

**Prueba de aceptación**

Detener al trabajador con una barrera justo al terminar, enviar otra señal y liberarlo. Debe ejecutarse una segunda ronda sin esperar al temporizador. Una ráfaga durante la primera ronda debe agruparse y nunca solapar dos ejecuciones.

<a id="b02"></a>

### B02 · Impedir sincronizaciones simultáneas de la mempool — `galben-p2p-service`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-service` | `mempool.go` | `./galben-p2p-service/mempool.go` |
| Código | `galben-p2p-service` | `sync.go` | `./galben-p2p-service/sync.go` |
| Código | `galben-p2p-service` | `service.go` | `./galben-p2p-service/service.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |

**Qué ocurre**

`lastPool` limita la frecuencia de inicio. Cada `poolFrom` tiene su propio plazo y el recorrido de varios pares puede durar más que el intervalo completo.

**Cómo corregirlo**

1. Reservar una única ejecución antes de lanzar `syncPool`. Comprobar en la misma transición si la función está habilitada y si ha transcurrido el intervalo.
2. Liberar la reserva en todas las salidas, incluidas cancelación, lista vacía y rechazo del lanzamiento. Definir si el intervalo se mide desde el inicio o el final y conservar el criterio actual salvo motivo medido.
3. Agrupar peticiones repetidas y respetar la cancelación del servicio. Evitar mantener el bloqueo de pares durante llamadas de red.

**Prueba de aceptación**

Bloquear la primera consulta más de un intervalo y disparar varias señales. Medir un máximo de una ejecución activa. Tras cancelarla debe poder iniciarse una nueva sin permisos retenidos.

<a id="b03"></a>

### B03 · Aislar los bytes que entrega la cola — `galben-ledger`, `galben-validation`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-validation` | `pending.go` | `./galben-validation/pending.go` |
| Código | `galben-ledger` | `pending.go` | `./galben-ledger/pending.go` |
| Prueba | `galben-validation` | `pending_test.go` | `./galben-validation/pending_test.go` |

**Qué ocurre**

`Take` clona la trama cuando reutiliza la validación local. En la ruta ordinaria entrega `e.raw` directamente. Un consumidor que la cambie puede afectar al siguiente intento después de `Release`.

**Cómo corregirlo**

1. Aplicar el mismo contrato de propiedad a las dos rutas. Empezar por devolver una copia independiente y medir su coste en C03.
2. Mantener la trama original mientras el candidato esté reclamado. `Release` debe permitir un nuevo intento y `Confirm` debe retirar bytes, marcas y referencias una sola vez.
3. Distinguir pérdida de contexto, espera temporal y rechazo definitivo durante la revalidación. Evitar dejar una entrada definitivamente inválida bloqueando la familia y evitar retirar una entrada por un error transitorio.

**Prueba de aceptación**

Obtener una trama remota, modificar la copia, liberar y solicitar de nuevo. Comparar con el original byte a byte. Repetir en la ruta local y verificar que dos consumidores no puedan reclamar el mismo candidato.

<a id="b04"></a>

### B04 · Cerrar el ledger sin interrumpir operaciones admitidas — `galben-ledger`, `galben-p2p-service`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-ledger` | `ledger.go` | `./galben-ledger/ledger.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Código | `galben-ledger` | `pending.go` | `./galben-ledger/pending.go` |
| Código | `galben-p2p-service` | `service.go` | `./galben-p2p-service/service.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |

**Qué ocurre**

El cierre espera al mantenimiento interno. El contador `busy` sirve para ceder durante la poda, pero el ledger usado directamente carece de una espera general que cubra todas las operaciones externas.

**Cómo corregirlo**

1. Inventariar entradas públicas que usan disco o callbacks, incluidas sesiones de rama. Registrar la admisión y el paso a cierre bajo la misma coordinación, antes de empezar a esperar.
2. Rechazar trabajo nuevo con el error de cierre existente. Detener tareas periódicas y cancelar las descargas propias. Para proveedores externos sin cancelación, documentar cómo deben finalizar.
3. Esperar fuera de los bloqueos que necesitan los trabajadores. Evitar contar dos veces llamadas internas de una misma operación. Cerrar el almacenamiento una sola vez y compartir el resultado entre cierres simultáneos.

**Prueba de aceptación**

Pausar una lectura, una adopción y una recuperación. Solicitar dos cierres concurrentes y comprobar que se rechazan entradas nuevas. Liberar las operaciones y verificar el cierre y la reapertura sin bloqueos ni accesos posteriores a Pebble.

<a id="b05"></a>

### B05 · Recuperar suscripciones Gossip interrumpidas — `galben-p2p-gossip`, `galben-p2p-service`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-gossip` | `topics.go` | `./galben-p2p-gossip/topics.go` |
| Código | `galben-p2p-service` | `service.go` | `./galben-p2p-service/service.go` |
| Prueba | `galben-p2p-gossip` | `topics_test.go` | `./galben-p2p-gossip/topics_test.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |

**Qué ocurre**

Ya se registra la salida inesperada de `sub.Next` por tema. Actualmente el consumidor termina y la suscripción queda sin recuperación automática.

**Cómo corregirlo**

1. Asignar un único responsable a cada tema. Diferenciar la cancelación del servicio de un fallo inesperado y conservar el último error en `MaintenanceError`.
2. Cancelar la suscripción anterior antes de reintentar sobre el tema existente. Usar espera creciente acotada y cancelable. Evitar registrar un segundo validador o duplicar consumidores.
3. Limpiar solo la incidencia del tema recuperado cuando la nueva suscripción esté operativa. Si falla repetidamente, mantener visible el estado degradado y espaciar los intentos.

**Prueba de aceptación**

Simular fallo en transacciones mientras siguen llegando bloques. Restaurar el tema, recibir una publicación una sola vez y comprobar que el cierre interrumpe la espera sin volver a suscribirse.

<a id="b06"></a>

### B06 · Publicar la identidad del nodo de forma atómica — `galben-p2p-discovery`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-discovery` | `book.go` | `./galben-p2p-discovery/book.go` |
| Prueba | `galben-p2p-discovery` | `book_test.go` | `./galben-p2p-discovery/book_test.go` |

**Qué ocurre**

`Identity` crea directamente `peer.key` y lo rellena después. Una interrupción puede dejar el nombre definitivo apuntando a un archivo incompleto.

**Cómo corregirlo**

1. Si ya existe una identidad válida, reutilizarla. Si hay un archivo ilegible o dañado, informar y conservarlo para recuperación. Evitar sustituirlo silenciosamente.
2. Crear un temporal exclusivo en el mismo directorio con permisos privados. Escribir por completo, comprobar la escritura, sincronizar y cerrar antes de publicar.
3. Usar una operación de publicación que preserve un destino existente. Si otro proceso gana la creación, leer la identidad ganadora. Sincronizar el directorio cuando el sistema lo permita y limpiar solo los temporales propios.

**Prueba de aceptación**

Simular cortes antes y después de publicar y dos aperturas simultáneas. Las aperturas correctas deben coincidir en la misma identidad. Comprobar permisos y confirmar que un archivo previo dañado permanece intacto.

<a id="b07"></a>

### B07 · Tratar un fallo de publicación durable como resultado incierto — `galben-ledger`, `galben-storage-disk`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-storage-disk` | `activate.go` | `./galben-storage-disk/activate.go` |
| Código | `galben-storage-disk` | `store.go` | `./galben-storage-disk/store.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Prueba | `galben-storage-disk` | `prune_test.go` | `./galben-storage-disk/prune_test.go` |
| Prueba | `galben-ledger` | `history_test.go` | `./galben-ledger/history_test.go` |

**Qué ocurre**

Si `batch.Commit(pebble.Sync)` devuelve error, `Activate` puede continuar si vuelve a leer el marcador esperado. Esa lectura acredita visibilidad en la instancia actual. La persistencia tras un corte sigue sin quedar demostrada.

**Cómo corregirlo**

1. Examinar el contrato de error de la versión de Pebble fijada en `go.mod`. Distinguir error anterior al envío, confirmación correcta y resultado incierto después de intentar sincronizar.
2. Ante resultado incierto, registrar el fallo y bloquear publicaciones, poda y confirmaciones dependientes. Evitar tanto avanzar la vista en RAM por una simple lectura como reintentar a ciegas sobre un disco posiblemente avanzado.
3. Reabrir de forma controlada con B04. Reconstruir desde `current`, la generación activa y las intenciones `J`. Comprobar coherencia de alturas, estado y punta antes de reanudar. Si falta coherencia, detener la escritura y explicar la causa.
4. Aplicar el mismo criterio a la activación incremental y al cambio de generación. Conservar el error original en el diagnóstico incluso si la recuperación posterior tiene éxito.

**Prueba de aceptación**

Simular un fallo antes del commit y otro después de que el marcador resulte visible. Reabrir en ambos casos. Aceptar únicamente el estado anterior completo o el nuevo completo, con la intención coherente. Comprobar que nunca se reinsertan pagos dos veces.

<a id="fase-c"></a>

## Fase C · Rendimiento

<a id="c01"></a>

### C01 · Acortar el bloqueo durante la admisión de transacciones — `galben-ledger`, `galben-mempool`, `galben-validation`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-mempool` | `pool.go` | `./galben-mempool/pool.go` |
| Código | `galben-ledger` | `ledger.go` | `./galben-ledger/ledger.go` |
| Código | `galben-validation` | `validator.go` | `./galben-validation/validator.go` |
| Código | `galben-validation` | `standalone.go` | `./galben-validation/standalone.go` |
| Prueba | `galben-mempool` | `pool_test.go` | `./galben-mempool/pool_test.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |

**Qué ocurre**

`Pool.Add` mantiene el bloqueo exclusivo mientras calcula el identificador y valida la transacción. Una operación costosa retrasa otras altas y lecturas.

**Cómo corregirlo**

1. Capturar la vista padre inmutable y una copia estable de la transacción. Verificar duplicados conocidos con un bloqueo breve. Separar el trabajo independiente del estado de las comprobaciones de saldo, vigencia e historial.
2. Ejecutar el trabajo costoso fuera del bloqueo exclusivo, respetando los límites de concurrencia del validador. Evitar compartir objetos modificables del llamante.
3. Al confirmar, verificar de nuevo la vista, el identificador, la posición, la comisión de reemplazo y las cuotas. Si cambió el padre, reevaluar lo dependiente del estado. Acotar los reintentos y conservar una ruta segura de finalización.
4. Mantener atómicas la expulsión y la inserción. Preservar el criterio de llegada en empates. Medir también la espera del bloqueo del ledger para no trasladar allí el cuello de botella.

**Prueba de aceptación**

Hacer competir duplicados y reemplazos mientras cambia la punta. Comparar contenido, orden y contadores con una ejecución secuencial de referencia. Medir latencia de altas y lecturas simultáneas.

<a id="c02"></a>

### C02 · Aprovechar las últimas plazas de la plantilla — `galben-ledger`, `galben-mining`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-mining` | `select.go` | `./galben-mining/select.go` |
| Código | `galben-mining` | `job.go` | `./galben-mining/job.go` |
| Prueba | `galben-mining` | `select_test.go` | `./galben-mining/select_test.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |

**Qué ocurre**

`selectFrom` ya rellena y reintenta durante 16 pasadas. En el último intento recorta la lista de rechazadas al número de plazas. Si queda una plaza y la primera operación sigue sin fondos, otra posterior ya financiada puede quedar fuera.

**Cómo corregirlo**

1. Reproducir primero el caso de una plaza y tres rechazadas. La primera sigue sin saldo y la segunda recibe un crédito de una operación elegida en una pasada posterior.
2. Recorrer más candidatos rechazados con un presupuesto explícito de trabajo. Si falla un intento, restaurar saldos, reservas y posiciones antes de probar el siguiente.
3. Mantener la posibilidad de evaluar grupos que se financien conjuntamente. Respetar orden por emisor, depósitos, retiradas reservadas, comisiones, número máximo de operaciones y tamaño.
4. Conservar la validación final de la plantilla. Separar el presupuesto de selección de las reglas de validez del bloque. Evaluar con los datos de C08 antes de ampliar las 16 pasadas.

**Prueba de aceptación**

La segunda operación debe ocupar la plaza cuando sea válida y esté dentro del presupuesto. Probar también ciclos de financiación, reservas compartidas, ninguna operación válida y agotamiento del presupuesto.

<a id="c03"></a>

### C03 · Evitar trabajo repetido en la recepción de bloques — `galben-ledger`, `galben-p2p-service`, `galben-storage-disk`, `galben-validation`

**Prioridad** — Medir primero

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-service` | `blocks.go` | `./galben-p2p-service/blocks.go` |
| Código | `galben-p2p-service` | `sync.go` | `./galben-p2p-service/sync.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Código | `galben-validation` | `pending.go` | `./galben-validation/pending.go` |
| Código | `galben-storage-disk` | `store.go` | `./galben-storage-disk/store.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |
| Prueba | `galben-validation` | `pending_test.go` | `./galben-validation/pending_test.go` |

**Qué ocurre**

La ruta completa puede decodificar en `full` y otra vez en `Branch.Adopt`. El almacenamiento vuelve a serializar. La cola remota puede validar en `Submit` y después en `Take`. La revisión 2 ya reutiliza una transición local.

**Cómo corregirlo**

1. Contar por separado decodificaciones, serializaciones y validaciones en descarga histórica, cola remota y minería local. Identificar el tramo que más tiempo consume.
2. Como primer cambio, transportar junto a los bytes propios la representación ya decodificada dentro de una misma operación. Definir claramente quién libera el permiso y cuándo terminan las lecturas.
3. Conservar todas las verificaciones del contenido y del contexto. Reutilizar un resultado dependiente del estado solo para los mismos bytes inmutables y la misma vista padre, comprobando otra vez tiempo y selección.
4. Evitar fijar una vista por cada bloque remoto. Si el coste de conservar resultados supera la mejora medida, limitar el cambio a la decodificación del trayecto inmediato.

**Prueba de aceptación**

Comparar estados y errores con el recorrido original. Probar cambio de padre, activación diferida, fallo de escritura y liberación de permisos. Registrar el número de recorridos evitados por bloque.

<a id="c04"></a>

### C04 · Reanudar una rama interrumpida sin repetir el prefijo — `galben-ledger`, `galben-p2p-service`, `galben-storage-disk`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-service` | `sync.go` | `./galben-p2p-service/sync.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Código | `galben-storage-disk` | `store.go` | `./galben-storage-disk/store.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |
| Prueba | `galben-ledger` | `history_test.go` | `./galben-ledger/history_test.go` |

**Qué ocurre**

Una sesión de `Branch` ya reutiliza su vista mientras vive. Tras una interrupción se pierde el cursor. `Ledger.Compare` puede resolver puntas conocidas, pero una rama incompleta puede volver a pedir páginas anteriores.

**Cómo corregirlo**

1. Registrar un progreso acotado por punta y base local con la última cabecera enlazada y el último bloque validado. Mantener ambas alturas separadas.
2. Antes de solicitar un cuerpo, comprobar si el registro local aún lo conserva. Una cabecera conocida por sí sola no garantiza que exista el cuerpo.
3. Al reanudar, comprobar el enlace y el ancestro común. Si cambió la punta local o intervino la poda, reconstruir desde un punto comprobado o volver al localizador ordinario.
4. Caducar los cursores inactivos y limitar las vistas retenidas. Reutilizar A07 para las dependencias ausentes. Mantener intacto el criterio que diferencia prefijos incompletos de candidaturas publicables.

**Prueba de aceptación**

Interrumpir una rama tras varias páginas, cambiar de fuente y reanudar. Contar peticiones por hash. Los cuerpos disponibles no deben descargarse otra vez. Repetir con poda intermedia y con una nueva punta local.

<a id="c05"></a>

### C05 · Paginar el historial de una dirección — `galben-ledger`, `galben-storage-disk`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-storage-disk` | `index.go` | `./galben-storage-disk/index.go` |
| Código | `galben-ledger` | `ledger.go` | `./galben-ledger/ledger.go` |
| Referencia | `galben-ledger` | `network.go` | `./galben-ledger/network.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |

**Qué ocurre**

`Movements` recoge y ordena todas las coincidencias activas retenidas. Para obtener los últimos movimientos de una dirección con mucha actividad se procesa todo su historial.

**Cómo corregirlo**

1. Definir el orden de salida, el máximo por página y un cursor con altura, posición, identificador de desempate y punta de referencia. Explicar que la poda limita el historial disponible.
2. Comprobar el orden físico de las claves. Si no coincide con el orden solicitado, diseñar un índice ordenado con migración explícita. Recortar el resultado después de cargarlo entero no resuelve el coste.
3. Añadir una consulta paginada compatible con la API actual y respetar `AddressIndex` desactivado. Filtrar las ramas alternativas antes de consumir una posición de la página.
4. Si la punta o el historial retenido cambian entre páginas, devolver un cursor caducado o una respuesta explícita de cobertura incompleta. Evitar mezclar vistas silenciosamente.

**Prueba de aceptación**

Con una vista estable, concatenar páginas de tamaños 1, 3 y el máximo. Deben coincidir con `Movements` sin huecos ni duplicados. Probar varios pagos en un bloque, cursor inválido, poda y reorganización.

<a id="c06"></a>

### C06 · Reducir reordenaciones sin rehacer los índices existentes — `galben-mempool`

**Prioridad** — Medir primero

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-mempool` | `pool.go` | `./galben-mempool/pool.go` |
| Código | `galben-mempool` | `network.go` | `./galben-mempool/network.go` |
| Código | `galben-mempool` | `eviction.go` | `./galben-mempool/eviction.go` |
| Prueba | `galben-mempool` | `pool_test.go` | `./galben-mempool/pool_test.go` |

**Qué ocurre**

Las expulsiones ya usan tres colas de prioridad. `sorted` y `Page` conservan cachés distintas, pero altas y bajas frecuentes pueden forzar nuevas ordenaciones. `Rebase` sigue comprobando todas las entradas.

**Cómo corregirlo**

1. Contar reconstrucciones de cada caché entre altas, bajas, cambios de punta y lecturas. Separar cambios de pertenencia, cambios de prioridad y cambios de financiación.
2. Conservar los índices cuyo orden siga siendo válido. Si domina la paginación, ensayar primero un índice incremental por identificador. Si domina la minería, medir una vista ordenada por comisión y llegada.
3. Evitar mutar por detrás las listas que un consumidor de `Candidates` esté recorriendo. Conservar los índices de expulsión y el tratamiento de colisiones de identificadores cortos.
4. Mantener inicialmente la reevaluación completa de `Rebase`. Solo ensayar una parcial si cubre saldos, reservas, maduración, vencimientos, historiales y reorganizaciones y puede compararse contra la completa.

**Prueba de aceptación**

Alternar altas, bajas, cambios de financiación y páginas. Comparar orden y pertenencia con una lista ordenada desde cero. Un reemplazo fallido debe dejar intactos cuotas e índices. Medir también el coste de escritura.

<a id="c07"></a>

### C07 · Medir la persistencia de la sincronización histórica — `galben-ledger`, `galben-p2p-service`, `galben-storage-blockfile`, `galben-storage-disk`

**Prioridad** — Medir primero

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-storage-blockfile` | `files.go` | `./galben-storage-blockfile/files.go` |
| Código | `galben-storage-disk` | `store.go` | `./galben-storage-disk/store.go` |
| Código | `galben-storage-disk` | `activate.go` | `./galben-storage-disk/activate.go` |
| Código | `galben-p2p-service` | `sync.go` | `./galben-p2p-service/sync.go` |
| Prueba | `galben-storage-blockfile` | `files_test.go` | `./galben-storage-blockfile/files_test.go` |
| Prueba | `galben-storage-disk` | `prune_test.go` | `./galben-storage-disk/prune_test.go` |
| Prueba | `galben-ledger` | `history_test.go` | `./galben-ledger/history_test.go` |

**Qué ocurre**

Una extensión ordinaria puede sincronizar cuerpo, Undo, registro y activación por separado. Cuatro solicitudes de persistencia no equivalen necesariamente a cuatro operaciones físicas independientes.

**Cómo corregirlo**

1. Medir por separado tiempo de escritura de archivos, sincronización, commits y publicación. Mantener una referencia con bloques individuales y el mismo almacenamiento.
2. Si domina la espera de disco, ensayar pequeños lotes solo en la descarga histórica. Limitar por bytes, tiempo y número de bloques. Mantener la ruta normal de activación inmediata.
3. Asegurar que los cuerpos y datos de reversión sean durables antes de publicar referencias. Preservar el orden de las intenciones y el tratamiento de prefijos incompletos. Aplicar B07 a cada punto de confirmación.
4. Conservar el comportamiento actual si no se demuestra mejora o si cambia la semántica de recuperación. Documentar cuánto trabajo puede repetirse tras un corte.

**Prueba de aceptación**

Interrumpir antes y después de cada barrera de persistencia. Comparar punta, alturas, índices, intenciones y auditoría con la referencia. Medir bloques por segundo y tiempo hasta que un bloque queda confirmado.

<a id="c08"></a>

### C08 · Medir el coste real de construir plantillas — `galben-mempool`, `galben-mining`

**Prioridad** — Medir primero

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-mining` | `job.go` | `./galben-mining/job.go` |
| Código | `galben-mining` | `select.go` | `./galben-mining/select.go` |
| Prueba | `galben-mining` | `select_test.go` | `./galben-mining/select_test.go` |
| Código | `galben-mempool` | `pool.go` | `./galben-mempool/pool.go` |

**Qué ocurre**

El cálculo de saldos y movimientos de `settle` crea estructuras temporales. Los máximos teóricos de destinatarios no indican cuánto tarda una plantilla real.

**Cómo corregirlo**

1. Preparar conjuntos reproducibles con mempool vacía, transferencias simples, pagos por lotes, depósitos, ciclos y candidatos que reciben fondos tarde. Respetar límites de tamaño y recuento.
2. Medir por separado obtención de candidatos, decodificación, selección, liquidación y preparación del estado. Registrar entradas examinadas, pasadas, plazas libres, comisiones, tiempo y asignaciones.
3. Usar las mismas entradas, reloj, punta y claves de prueba antes y después de C02. Repetir sin otros trabajos de disco intensivos. Comparar medianas y dispersión.
4. Optimizar únicamente las fases dominantes. La reutilización de estructuras temporales debe preservar el aislamiento entre trabajos concurrentes.

**Prueba de aceptación**

Publicar las condiciones de cada ensayo y resultados comparables. Validar las plantillas obtenidas. Si cambia la selección, justificar el cambio con una plaza recuperada, mejores comisiones o una restricción documentada.

<a id="fase-d"></a>

## Fase D · Mantenimiento y verificación

<a id="d01"></a>

### D01 · Distinguir errores recuperables de invariantes internas — `galben-ledger`, `galben-p2p-service`, `galben-p2p-sync`

**Prioridad** — Mantenimiento

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-sync` | `headers.go` | `./galben-p2p-sync/headers.go` |
| Código | `galben-ledger` | `branch.go` | `./galben-ledger/branch.go` |
| Código | `galben-p2p-service` | `mempool.go` | `./galben-p2p-service/mempool.go` |
| Prueba | `galben-p2p-sync` | `headers_test.go` | `./galben-p2p-sync/headers_test.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |

**Qué ocurre**

Hay resultados descartados al obtener cabeceras, calcular hashes y propagar transacciones. Algunos dependen de invariantes internas y otros reflejan fallos operativos.

**Cómo corregirlo**

1. Revisar cada resultado ignorado y anotar qué garantiza su validez. Si la operación puede fallar, devolver el error con contexto al responsable de decidir el reintento.
2. Si falta una cabecera necesaria, detener la comparación o construcción del localizador sin fabricar un valor vacío. Conservar el último estado válido.
3. Distinguir la admisión local del resultado de difusión. Registrar fallos de propagación de manera acotada, respetando cancelaciones y evitando duplicar altas.

**Prueba de aceptación**

Simular una lectura fallida y una publicación interrumpida. Comprobar que la causa es consultable, que la transacción conserva su estado local y que un reintento no duplica entradas.

<a id="d02"></a>

### D02 · Sustituir números repetidos por sus constantes — `galben-block`, `galben-config`, `galben-p2p-service`

**Prioridad** — Mantenimiento

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-p2p-service` | `sync.go` | `./galben-p2p-service/sync.go` |
| Referencia | `galben-block` | `constants.go` | `./galben-block/constants.go` |
| Referencia | `galben-config` | `config.go` | `./galben-config/config.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |
| Prueba | `galben-block` | `codec_test.go` | `./galben-block/codec_test.go` |
| Prueba | `galben-config` | `config_test.go` | `./galben-config/config_test.go` |

**Qué ocurre**

La lectura de cabeceras usa el desplazamiento literal `64` y el cálculo de paralelismo usa `272` como tamaño de bloque en MiB. Ambos coinciden hoy con las constantes del proyecto.

**Cómo corregirlo**

1. Usar `block.HashSize` para el desplazamiento y conservar `block.HeaderSize` para el tamaño. Verificar la longitud antes de obtener el segmento.
2. Derivar los MiB por bloque de `block.MaxBlockSize` y `config.MiB`, redondeando hacia arriba si hay fracción. Preservar los tipos y límites actuales.
3. Sustituir solo literales que representen la misma magnitud. No tocar tamaños de protocolo ni la configuración de memoria.

**Prueba de aceptación**

Comparar los resultados anteriores y nuevos con valores por debajo, en el límite y por encima de un bloque. Verificar el mismo paralelismo y la lectura de una cabecera válida.

<a id="d03"></a>

### D03 · Comprobar la inicialización y la red de destino — `galben-config`, `galben-identity`, `galben-ledger`, `galben-mining`, `galben-storage-disk`

**Prioridad** — Media

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Código | `galben-identity` | `keys.go` | `./galben-identity/keys.go` |
| Código | `galben-mining` | `job.go` | `./galben-mining/job.go` |
| Código | `galben-config` | `config.go` | `./galben-config/config.go` |
| Código | `galben-storage-disk` | `store.go` | `./galben-storage-disk/store.go` |
| Prueba | `galben-identity` | `identity_test.go` | `./galben-identity/identity_test.go` |
| Prueba | `galben-config` | `config_test.go` | `./galben-config/config_test.go` |
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |

**Qué ocurre**

`Bytes` y `PublicKey` presuponen una clave inicializada. Además, el directorio distingue el modo de red, de modo que dos redes del mismo modo pueden compartir ruta. Ya existe una comprobación de identidad de red en disco.

**Cómo corregirlo**

1. Revisar los puntos de entrada que aceptan una clave o un firmante. Comprobar el estado antes de invocar métodos que requieren una clave válida y devolver un error identificable al llamante.
2. Preservar los contratos públicos existentes donde sea posible. Evitar usar una identidad vacía como sustituto o generar otra automáticamente ante un fallo.
3. Documentar un `DataDir` diferente por red del mismo modo. Ante una base incompatible, indicar la ruta y detener la apertura. Mantener la comprobación del identificador de red y evitar migraciones automáticas de directorios.

**Prueba de aceptación**

Probar clave ausente, objeto sin inicializar y clave válida. Abrir dos redes del mismo modo con una ruta compartida y después con rutas distintas. La incompatibilidad no debe sobrescribir la base existente.

<a id="d04"></a>

### D04 · Construir la batería de regresión y verificar la entrega conjunta — `galben-ledger`, `galben-p2p-service`, `galben-storage-disk`, `galben-validation`

**Prioridad** — Alta

| Uso | Carpeta en `galben-libs/` | Archivo en el repositorio | Ruta desde `galben-libs/` |
|---|---|---|---|
| Prueba | `galben-ledger` | `ledger_test.go` | `./galben-ledger/ledger_test.go` |
| Prueba | `galben-ledger` | `history_test.go` | `./galben-ledger/history_test.go` |
| Prueba | `galben-validation` | `pending_test.go` | `./galben-validation/pending_test.go` |
| Prueba | `galben-storage-disk` | `prune_test.go` | `./galben-storage-disk/prune_test.go` |
| Prueba | `galben-p2p-service` | `service_test.go` | `./galben-p2p-service/service_test.go` |

**Qué ocurre**

Las pruebas actuales dan una referencia útil. Una ejecución favorable del detector de carreras no demuestra que una señal siempre se procese ni que una operación de mantenimiento termine bajo carga.

**Cómo corregirlo**

1. Añadir primero un caso mínimo por corrección. Controlar el tiempo y el orden de ejecución con relojes y barreras. Evitar depender de pausas arbitrarias para reproducir concurrencia.
2. Comparar cada cambio de rama con una ejecución de referencia. Revisar punta, trabajo, metadatos, registros, saldos, índices, intenciones y resultado de la auditoría al reabrir.
3. Ejecutar la matriz final en almacenamiento temporal y con pares locales. Guardar versión de Go, configuración, semilla aleatoria, duración y resultado. Separar mediciones de rendimiento de pruebas de estrés.
4. Reunir en una copia limpia las revisiones exactas de los módulos y el archivo `./go.work`. Repetir la compilación y las pruebas de integración. Si se distribuye un ZIP, conservar la estructura de carpetas y repetir la prueba tras extraerlo. Excluir datos del nodo, claves, cachés y temporales.
5. Si `./SHA256SUMS` cubre archivos cambiados, comprobar su alcance y actualizarlo mediante el procedimiento de publicación del proyecto. Conservar el historial de revisiones y resultados junto al plan de `galben-node/`.

**Prueba de aceptación**

Cada corrección tiene una prueba que demuestra el comportamiento esperado. La copia limpia reproduce los resultados publicados con los módulos registrados. Los escenarios omitidos constan como pendientes y se documenta cualquier cambio de formato.

## Correspondencia con los dos informes

**I** identifica la primera revisión de `respuesta_prompt2.md`. **II** identifica la segunda. Las filas agrupadas reúnen observaciones sobre el mismo proceso. Una referencia a una tarea indica el alcance propuesto, sin dar por cierta toda la gravedad del informe.

| Referencia | Evaluación | Tratamiento |
|---|---|---|
| I 2.1 · II 1.1 | El ZIP de referencia compiló. El árbol nuevo tampoco contiene el archivo citado | Preparación y D04 |
| I 2.2 · II 3.1 | Las cabeceras permanecen en RAM por diseño | Mantener |
| I 2.3 · II 3.3 | Reconstrucción desde génesis si falta Undo | Mantener y mejorar A05 y A07 |
| I 2.4 · II 2.8 | Estado pendiente por ramas sin resolver | A02 |
| I 2.5 · II 3.9 | Aplazamiento posible bajo carga | A03 |
| I 3.1 | Financiación pendiente de hasta casi el 100 % | Decisión de política aparte |
| I 3.2–3.4 · II 3.5–3.7 | Bloqueo, reevaluación y ordenación | C01 y C06 |
| I 4.1–4.3 | Señales, solapamiento y selección de fuentes | B01, B02 y A07 |
| I 5.1–5.3 · II 3.4 y 3.10 | Procesamiento, disco y consultas | C03, C07 y C05 |
| I 6.1–6.2 · II 2.1 | Calidad y coste de la selección | C02 y C08 |
| I 7.1–7.2 | Errores ignorados y literales | D01 y D02 |
| I 7.3 · II 3.2 | Estimación del consumo total | Excluido por indicación del usuario |
| II 1.2 y 2.10 | Retención y propiedad de bytes | A01 y B03 |
| II 2.2–2.3 | Reinserción y presión física | A08 y A04 |
| II 2.4–2.5 | Cuota del historial y listas de arranque | Mantener alcance documentado |
| II 2.9 y 4.4 | Dependencias de candidatos y reinicio | A05 y A06 |
| II 3.8 | Repetición de trabajo tras interrupciones | C04 |
| II 5 | Identidad, publicación, cierre, inicialización y suscripciones | B04–B07 y D03 |
| I 8 · II 6 | Ampliación de pruebas | D04 y criterios de cada tarea |

### Cuestiones para una decisión separada

- **Política de admisión.** Reducir la cuota de financiación pendiente o cambiar los límites de propagación de II 5 alteraría qué pagos admite o difunde cada nodo. Preparar antes una comparación con pagos circulares y financiación conjunta. C01 conserva la política actual.
- **Protocolo y validación.** II 1.3, 2.6 y 2.7 plantean cuestiones sobre descarga, compatibilidad de red y comprobaciones previas. II 5 incluye también la lectura de transacciones indexadas. Mantener estas observaciones diferenciadas de las optimizaciones de rendimiento. Ninguna autoriza a omitir comprobaciones existentes.
- **Reglas de consenso.** II 4.1–4.3 requieren contrastar la finalidad de las retiradas del génesis, ASR y la dificultad con la especificación de Galben. Conservar las reglas vigentes durante esta revisión.
- **Alcance de la poda.** La cuota contabiliza el historial gestionado. Los índices, la base de datos, los archivos auxiliares y el espacio temporal pueden elevar la ocupación del volumen. A04 conserva esa distinción.

## Matriz mínima de comprobación

| Escenario | Tareas | Resultado exigido |
|---|---|---|
| Reloj avanzado, retroceso y reinicio | A01, A06 | Sin activación prematura ni renovación infinita |
| Rama pendiente sin fuentes y posterior recuperación | A02, A05, A07, C04 | Punta confirmada estable hasta disponer de datos válidos |
| Poda interrumpida o sin margen físico | A03, A04, B07 | Avance comprobable o motivo de bloqueo explícito |
| Reorganización con mempool llena | A08, C01, C06 | Reintentos acotados, cuotas coherentes y sin duplicados |
| Señales simultáneas y cierre | B01–B05 | Sin trabajo perdido, lecturas mutables ni tareas activas tras cerrar |
| Corte durante la escritura | A06, B06, B07, C07 | Identidad y estado recuperables de forma coherente |
| Plantillas con financiación conjunta | C02, C08 | Bloques válidos y aprovechamiento medido |
| Cambio de punta y consulta paginada | C03–C05 | Sin resultados mezclados ni repetición innecesaria de datos locales |
| Instalación limpia | D01–D04 | Errores comprensibles, compilación y pruebas reproducibles |

<a id="pruebas-modulos"></a>

## Comandos para los módulos de galben-libs

Cada bloque de Bash se inicia en `~/dev/galben/galben-libs/`. Los paréntesis conservan el directorio de la terminal. Los comandos son propuestas de verificación para la distribución nueva. No se han ejecutado en esos repositorios.

### 1. Comprobar qué módulos se utilizan

```bash
(
  set -eu
  export GOWORK="$PWD/go.work"
  go version
  go env GOWORK
  go work edit -json
  go list -m -f '{{if .Main}}{{.Path}} {{.Dir}}{{end}}'
)
```

Comprobar que los directorios locales de los módulos implicados aparecen en la salida. Si falta alguno, aclarar qué versión resuelve Go antes de interpretar los resultados. El árbol muestra 29 carpetas con `go.mod`. El contenido de `go.work` determina cuáles se prueban juntas.

### 2. Probar una tarea concreta

Ejemplo para A01. Las dos rutas apuntan a módulos distintos. Al trabajar en otra tarea, sustituirlas por las carpetas de su tabla, incluyendo los consumidores afectados.

```bash
(
  set -eu
  export GOWORK="$PWD/go.work"
  go test -count=1 ./galben-validation/... ./galben-ledger/...
)
```

### 3. Verificar todos los módulos del árbol

Ejecutar cada operación desde el directorio que contiene el `go.mod` correspondiente. Una ejecución de `go test ./...` en `galben-node/` por sí sola no recorre los repositorios hermanos.

```bash
(
  set -eu
  export GOWORK="$PWD/go.work"
  for manifest in ./galben-*/go.mod; do
    module=$(dirname "$manifest")
    printf '\n== %s ==\n' "$module"
    (
      cd "$module"
      go mod verify
      go build ./...
      go vet ./...
      go test -count=1 ./...
      go test -race -count=1 -timeout=15m ./...
    )
  done
)
```

Usar una plataforma que admita el detector de carreras. Si un módulo está destinado a distribuirse de forma independiente, comprobar también su resolución con `GOWORK=off` cuando sus dependencias estén disponibles. Registrar por separado los resultados de integración y los de ejecución independiente.

### 4. Repetir pruebas de concurrencia y ramas largas

```bash
(
  set -eu
  export GOWORK="$PWD/go.work"
  go test -race -short -shuffle=on -count=10 -timeout=30m \
    ./galben-ledger/... ./galben-validation/... ./galben-p2p-service/... \
    ./galben-storage-disk/... ./galben-mempool/... ./galben-mining/...
  GALBEN_LONG_TESTS=1 go test -timeout=15m -count=1 \
    -run '^TestBranchProfiles$' -v ./galben-ledger/...
)
```

Confirmar en la salida que `TestBranchProfiles` sigue presente en `./galben-ledger/ledger_test.go`, que se ejecutaron los cinco perfiles y que cada rama alcanzó los 1.000 bloques. Si el nombre cambió, ajustar el filtro. Una ejecución sin pruebas seleccionadas no acredita el ensayo.

### 5. Medir por separado

```bash
(
  set -eu
  export GOWORK="$PWD/go.work"
  go test -p 1 -run '^$' -bench . -benchmem -count=5 \
    ./galben-mining/... ./galben-mempool/... ./galben-ledger/...
)
```

Conservar las salidas de ambas versiones sin otras pruebas de disco intensivas en paralelo. Comprobar que los ensayos de C08 se hayan añadido antes de dar esa tarea por medida.

La prueba larga comprueba el avance de dos ramas y la conservación de la punta en un empate. Debe complementarse con un cambio efectivo de rama, una reapertura y una poda forzada con cuota pequeña. Una interrupción simulada de escritura tampoco acredita por sí sola el comportamiento ante un corte físico de alimentación.

## Registro de cierre por tarea

Copiar esta ficha para cada cambio y adjuntarla al informe de verificación de la siguiente versión.

- [ ] Identificador, comportamiento anterior y caso que lo demuestra.
- [ ] Carpeta de cada repositorio, revisión de partida, revisión final y rutas relativas modificadas.
- [ ] Módulos consumidores probados conjuntamente y versión de Go utilizada.
- [ ] Prueba automática añadida y resultado sobre la versión corregida.
- [ ] Comprobación de compatibilidad, persistencia y recuperación cuando corresponda.
- [ ] Mediciones antes y después para cualquier afirmación de rendimiento.
- [ ] Limitaciones pendientes y procedimiento de vuelta atrás si afecta a datos persistentes.
