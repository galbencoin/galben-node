He revisado el contenido de `files(10).zip`, comparándolo con la revisión anterior y con las 23 correcciones que indicas que se han aplicado.

También he compilado los módulos, ejecutado las pruebas, utilizado el detector de carreras y realizado comprobaciones adicionales de recuperación.

**Mi valoración general es positiva. La implementación ha mejorado considerablemente, aunque todavía hay algunos puntos que corregiría antes de dar por cerrada esta revisión.**

# 1. Resultados de las comprobaciones

| Comprobación | Resultado |
|---|---|
| Repositorios examinados | 29 |
| Archivos Go | 121 |
| Compilación y pruebas ordinarias | ✅ Superadas |
| Análisis estático `go vet` | ✅ Superado |
| Detector de carreras con `-short` | ❌ Fallo en Gossip |
| Pruebas adicionales de recuperación | ⚠️ Dos problemas encontrados |
| Benchmarks seleccionados | ✅ Ejecutados |

El ZIP no incluye `go.work`. He realizado las comprobaciones por módulo utilizando las dependencias locales declaradas en sus respectivos `go.mod`.

He excluido C08, D02, D03 y D04 de la valoración, tal como has indicado.

# 2. Estado de las 23 correcciones

Utilizo la siguiente clasificación.

- 🟢 **Aceptable.** Considero que la solución cumple razonablemente el objetivo.
- 🟡 **Aceptable con observaciones.** La solución es válida, aunque admite mejoras.
- 🔴 **Pendiente de corrección.** He encontrado un problema concreto que impide darla por cerrada.

## Fase A — Funcionamiento y recuperación

| Punto | Corrección | Estado |
|---|---|---|
| A01 | Caducidad de bloques futuros | 🟢 Aceptable |
| A02 | Sincronización y cobertura parcial | 🟢 Aceptable |
| A03 | Progreso de la poda bajo carga | 🟢 Aceptable |
| A04 | Poda por espacio físico insuficiente | 🟡 Con observaciones |
| A05 | Protección del historial pendiente | 🟢 Aceptable |
| A06 | Persistencia de bloques locales pendientes | 🔴 Corregir |
| A07 | Rotación de fuentes históricas | 🟢 Aceptable |
| A08 | Reinserción de transacciones por capacidad | 🟢 Aceptable |

## Fase B — Concurrencia y robustez

| Punto | Corrección | Estado |
|---|---|---|
| B01 | Pérdida de señales de sincronización | 🟢 Aceptable |
| B02 | Sincronizaciones simultáneas del mempool | 🟢 Aceptable |
| B03 | Propiedad de los datos de la cola | 🟢 Aceptable |
| B04 | Cierre ordenado del ledger | 🟢 Aceptable |
| B05 | Recuperación de suscripciones Gossip | 🔴 Corregir pruebas |
| B06 | Escritura atómica de la identidad | 🟢 Aceptable |
| B07 | Tratamiento de persistencia incierta | 🟡 Con observaciones |

## Fase C — Rendimiento

| Punto | Corrección | Estado |
|---|---|---|
| C01 | Reducción del bloqueo de la mempool | 🟢 Aceptable |
| C02 | Aprovechamiento de plazas de minería | 🟢 Aceptable |
| C03 | Procesamiento redundante de bloques | 🟢 Aceptable |
| C04 | Reanudación de ramas interrumpidas | 🟢 Aceptable |
| C05 | Paginación del historial | 🟢 Aceptable |
| C06 | Ordenación incremental de la mempool | 🟢 Aceptable |
| C07 | Persistencia durante la sincronización | 🟡 Con observaciones |
| C08 | Rendimiento de plantillas | ⚪ Excluido |

## Fase D — Mantenimiento

| Punto | Corrección | Estado |
|---|---|---|
| D01 | Tratamiento de errores ignorados | 🟢 Aceptable |
| D02 | Constantes duplicadas | ⚪ Excluido |
| D03 | Inicialización y directorios | ⚪ Excluido |
| D04 | Batería general de regresión | ⚪ Excluido |

### Resumen

| Clasificación | Cantidad |
|---|---:|
| 🟢 Aceptables | 18 |
| 🟡 Con observaciones | 3 |
| 🔴 Pendientes de corrección | 2 |
| ⚪ Excluidas | 4 |

---

# 3. Problemas que corregiría obligatoriamente

## 🔴 3.1. A06 — Reducir los límites de configuración puede impedir arrancar el nodo

**Proyectos afectados:** `galben-storage-disk`, `galben-ledger`.

**Archivos:**

- `./galben-storage-disk/local.go`
- `./galben-storage-disk/store.go`
- `./galben-ledger/ledger.go`
- `./galben-ledger/pending.go`

### Problema

La nueva implementación conserva los bloques locales pendientes mediante registros persistentes identificados con la clave `L`.

La idea me parece adecuada. Permite recuperar bloques minados sin reintroducir el antiguo sistema de snapshots.

Sin embargo, durante la apertura de la base de datos, `loadLocals()` aplica los límites de configuración actuales a los bloques que ya estaban guardados.

En `local.go` aparece esta comprobación.

```go
if err := s.checkLocal(c.size); err != nil {
    return err
}
```

Si el usuario reduce los límites después de guardar los candidatos, puede resultar imposible abrir la base de datos.

### Prueba que he realizado

1. Crear un nodo de prueba.
2. Minar dos bloques locales pendientes de activación.
3. Cerrar correctamente el nodo.
4. Reducir `MaxPendingBlocks` a 1.
5. Avanzar el reloj hasta que ambos bloques sean elegibles.
6. Intentar abrir el nodo.

**Resultado real obtenido:**

```text
local candidate storage limit reached
```

Después he restaurado el límite a 2.

```text
height 1 pending false
```

El nodo ha podido arrancar y recuperar correctamente los candidatos.

### Consecuencia

Una configuración válida puede impedir la apertura de una base de datos que también es válida.

Puede ocurrir al modificar:

- `GALBEN_MAX_PENDING_BLOCKS`
- `GALBEN_MAX_PENDING_MEMORY_MIB`

He reproducido directamente el primer caso. El segundo comparte la misma comprobación.

### Cómo lo corregiría

- Separar los límites de admisión de nuevos candidatos de la recuperación de registros existentes.
- Permitir cargar los metadatos de todos los candidatos persistidos.
- Recuperar sus cuerpos progresivamente según la capacidad disponible.
- Impedir nuevas admisiones mientras se supere el presupuesto configurado.
- Conservar el orden de llegada y la prioridad original.
- Informar del exceso temporal mediante los diagnósticos del nodo.

No eliminaría automáticamente candidatos minados para ajustarme al nuevo límite.

**Prioridad alta.**

---

## 🔴 3.2. A06 — Un bloque persistido puede quedar pendiente hasta reiniciar el nodo

**Proyectos afectados:** `galben-ledger`, `galben-validation`, `galben-storage-disk`.

**Archivos:**

- `./galben-ledger/ledger.go`
- `./galben-ledger/pending.go`
- `./galben-validation/pending.go`
- `./galben-storage-disk/local.go`

### Problema

Existe una situación en la que el almacenamiento del candidato termina correctamente, pero la confirmación de dicha operación devuelve un error.

El proyecto incluye una prueba llamada:

```go
TestLocalLostAcknowledgement
```

La prueba contempla esta posibilidad, lo cual es positivo.

Sin embargo, la recuperación que comprueba depende de que se vuelva a enviar manualmente el bloque firmado.

El problema es que la lista de candidatos locales pendientes de restaurar se inicializa durante la apertura.

```go
l.waiting = db.LocalCandidates()
```

Si aparece un registro persistido después de esa inicialización y falla su incorporación a la cola, el procesamiento periódico puede desconocerlo.

### Prueba adicional que he realizado

He reproducido el escenario de pérdida de confirmación que utiliza el propio proyecto, pero sin reenviar manualmente el bloque.

Después he avanzado el reloj y ejecutado tres veces `Process()`.

| Momento | Altura | Activación pendiente |
|---|---:|---|
| Después del fallo simulado | 0 | Sí |
| Después de tres procesamientos | 0 | Sí |
| Después de reiniciar | 1 | No |

**El bloque estaba correctamente almacenado y podía recuperarse, pero el nodo necesitó reiniciarse para encontrarlo.**

Esta prueba simula la pérdida de confirmación. No representa una reproducción física de un fallo de disco.

### Cómo lo corregiría

Implementaría una reconciliación entre:

- Los candidatos locales persistidos.
- Los candidatos presentes en la cola.
- Los candidatos pendientes de restauración.
- Las intenciones de activación durable.

Cuando se detecte un error de publicación local, debería programarse una comprobación de los registros pendientes.

No hace falta recorrer todos los cuerpos ni toda la base de datos cada segundo. Se puede mantener una revisión o una marca de reconciliación pendiente.

También conservaría la posibilidad de reintentar manualmente el mismo bloque de manera idempotente.

**Prioridad alta.**

---

## 🔴 3.3. B05 — El detector de carreras continúa fallando en Gossip

**Proyecto afectado:** `galben-p2p-gossip`.

**Archivo:**

- `./galben-p2p-gossip/topics_test.go`

### Problema

He ejecutado las pruebas con el detector de carreras y he obtenido fallos en dos pruebas.

```text
WARNING: DATA RACE

--- FAIL: TestSubscriptionRecovery
--- FAIL: TestSubscriptionBackoffAndShutdown

FAIL galben.org/node/internal/p2p/gossip
```

He repetido la ejecución y el problema se ha reproducido.

Las variables afectadas incluyen:

- `attempts`
- `reports`

Una goroutine modifica estas variables mientras la goroutine principal de la prueba consulta sus valores.

### ¿Afecta al funcionamiento real del nodo?

**Los fallos que he reproducido se encuentran en el código de las pruebas.**

No he encontrado en estas trazas una carrera equivalente demostrada en la implementación de producción de `topics.go`.

La implementación de recuperación me parece razonable:

- Cancela la suscripción anterior.
- Intenta crear una nueva.
- Aplica esperas progresivas hasta un minuto.
- Conserva el diagnóstico hasta recibir correctamente un mensaje.
- Permite interrumpir la espera durante el cierre.

### Cómo lo corregiría

Protegería los contadores y los registros de eventos compartidos mediante sincronización explícita.

Además, evitaría utilizar únicamente el avance del reloj simulado como garantía de que todas las lecturas y escrituras están coordinadas.

Después exigiría superar esta comprobación.

```bash
cd galben-p2p-gossip
go test -race -count=50 ./...
```

Es una corrección pequeña y localizada.

**Prioridad media.**

---

# 4. Correcciones aceptables con observaciones

## 🟡 4.1. A04 — Poda de emergencia y escrituras incompletas

**Proyectos afectados:** `galben-storage-disk`, `galben-storage-blockfile`.

**Archivos:**

- `./galben-storage-disk/store.go`
- `./galben-storage-disk/prune.go`
- `./galben-storage-blockfile/files.go`

La implementación de la poda de emergencia me parece bastante buena.

Ahora contempla:

- Espacio físico disponible.
- Presupuesto configurado de historial.
- Margen de recuperación.
- Registros protegidos.
- Espacio temporal para compactación.
- Modo archivo.
- Ausencia de progreso efectivo.
- Interrupciones del mantenimiento.

### Observación pendiente

En `stageWith()` se pueden escribir los cuerpos y los datos Undo antes de completar la publicación de sus referencias en Pebble.

Si se produce un fallo después de alguna de esas escrituras y antes de publicar el registro, pueden quedar bytes sin referencias en los segmentos.

La recuperación durante el arranque contempla registros sobrantes, pero convendría comprobar especialmente su recuperación durante la ejecución normal, sin reiniciar.

Este escenario resulta particularmente importante cuando el disco ya tiene poco espacio libre.

### Recomendación

Añadir pruebas específicas para:

1. Escritura correcta del cuerpo y fallo posterior del Undo.
2. Escritura correcta de ambos y fallo antes del commit.
3. Reintentos consecutivos con espacio insuficiente.
4. Recuperación de espacio sin reiniciar.

No he confirmado una pérdida de datos en estos casos. Lo considero una comprobación adicional necesaria para cerrar completamente A04.

---

## 🟡 4.2. B07 — Tratamiento desigual de los errores de persistencia

**Proyecto afectado:** `galben-storage-disk`.

**Archivos:**

- `./galben-storage-disk/activate.go`
- `./galben-storage-disk/store.go`
- `./galben-storage-disk/local.go`
- `./galben-storage-disk/prune.go`

### Lo que está bien

Se ha introducido correctamente el concepto de almacenamiento en cuarentena mediante:

```go
ErrUncertain
```

Y la función:

```go
quarantine()
```

Cuando determinadas publicaciones sincronizadas fallan, se impiden nuevas operaciones sobre la instancia de almacenamiento.

Esto soluciona el problema principal que señalamos anteriormente.

### Lo que revisaría

El tratamiento no es uniforme en todas las operaciones persistentes.

| Operación | Tratamiento ante error |
|---|---|
| Activación de cadena | Cuarentena |
| Publicación de registros de bloques | Cuarentena |
| Resolución de intenciones | Cuarentena |
| Guardado de candidatos locales | Devuelve el error |
| Eliminación de candidatos locales | Depende del llamante |
| Eliminación durante la poda | Devuelve el error |
| Publicación de referencias durante compactación | Devuelve el error |

Por ejemplo, en `prune.go`, durante la compactación, una actualización de referencias puede devolver directamente el error sin aplicar la política de cuarentena.

### Recomendación

Centralizar la clasificación de errores de escritura durable.

Distinguiría expresamente entre:

- Error anterior a la escritura.
- Escritura rechazada por falta de espacio.
- Escritura confirmada.
- Escritura cuyo resultado durable es incierto.

No aplicaría una cuarentena indiscriminada a cualquier error recuperable.

**La corrección principal de B07 es aceptable. Ampliaría su cobertura antes de considerarla completamente terminada.**

---

## 🟡 4.3. C07 — Se ha implementado la medición, pero se mantiene la persistencia individual

**Proyectos afectados:** `galben-storage-disk`, `galben-storage-blockfile`, `galben-p2p-service`.

La implementación incluye ahora estadísticas de persistencia y benchmarks específicos.

Entre ellos:

```go
BenchmarkHistoryPersistence
```

He ejecutado este benchmark y ha funcionado correctamente.

En esta ejecución he obtenido aproximadamente **64 bloques por segundo** durante el ensayo concreto de persistencia histórica.

Este resultado depende del almacenamiento, la carga simultánea y los bloques sintéticos empleados. No debe interpretarse como una estimación del rendimiento real de la red.

### Situación actual

El procesamiento continúa manteniendo las barreras de persistencia individuales para:

- Cuerpo del bloque.
- Datos Undo.
- Registro del bloque.
- Activación.

No se ha implementado una agrupación general de commits históricos.

### Mi valoración

**Me parece aceptable conservar este comportamiento por ahora.**

El plan pedía medir antes de modificar las garantías de persistencia. La instrumentación ya está disponible y existen pruebas de interrupción.

Solo abordaría la agrupación de escrituras si los benchmarks representativos justifican su complejidad.

---

# 5. Correcciones que considero especialmente bien resueltas

## 🟢 A03 — Poda incremental

La incorporación de `PruneStep`, los cursores de poda y los turnos reservados de mantenimiento resuelve razonablemente el problema anterior.

Especialmente positivo:

- Trabajo dividido en unidades.
- Conservación del progreso.
- Liberación de bloqueos entre unidades.
- Comprobación de cambios de rama.
- Protección dinámica del historial.
- Diagnósticos de bloqueo.

No cambiaría su arquitectura actualmente.

## 🟢 A08 — Reinserción de transacciones

El nuevo archivo:

`./galben-mempool/reinsertion.go`

Implementa una solución bastante completa.

| Parámetro | Valor |
|---|---:|
| Máximo de entradas pendientes | 4.096 |
| Presupuesto máximo adicional | 16 MiB |
| Entradas examinadas por ciclo | 64 |
| Espera inicial | 1 segundo |
| Espera máxima | 1 minuto |

También incorpora deduplicación, caducidad, comprobación de financiación y estadísticas independientes.

Considero esta corrección suficientemente resuelta.

## 🟢 C01 — Validación concurrente del mempool

El nuevo mecanismo `AddWithLock()` realiza el trabajo principal fuera del bloqueo exclusivo de la mempool y vuelve a comprobar el contexto antes de confirmar la admisión.

Además, conserva el orden de llegada independientemente del tiempo que necesite cada validación.

Los reintentos de reinserción todavía pueden ejecutar trabajo bajo bloqueo, pero están acotados.

Aceptaría la implementación actual.

## 🟢 C02 — Selección de transacciones durante la minería

La nueva función `retryRejected()` soluciona el problema de la última plaza disponible.

Ahora contempla:

- Reconsideración de candidatos posteriores.
- Presupuesto limitado de trabajo.
- Conservación de los saldos anteriores.
- Financiación conjunta.
- Reconsideración de ciclos.
- Protección de retiradas y depósitos previamente contabilizados.

También se han añadido pruebas específicas.

```go
TestLastSlotAfterLateCredit
TestRetryFundingCycle
```

Ambas han superado las comprobaciones.

## 🟢 C03 — Eliminación de procesamiento redundante

He ejecutado los benchmarks correspondientes.

### Descarga histórica

| Operación por bloque | Referencia | Implementación nueva |
|---|---:|---:|
| Deserializaciones | 2 | 1 |
| Serializaciones adicionales | 1 | 0 |
| Validaciones completas | 1 | 1 |

### Recepción remota con activación inmediata

| Operación por bloque | Referencia | Implementación nueva |
|---|---:|---:|
| Deserializaciones | 2 | 1 |
| Validaciones completas | 2 | 1 |
| Reutilizaciones de transición | 0 | 1 |

Los bloques remotos diferidos pueden seguir necesitando una segunda validación. Me parece una decisión razonable para evitar retener indefinidamente vistas provisionales.

**Aquí existe una mejora medible y directamente comprobable.**

## 🟢 C04 — Reanudación de sincronizaciones

Me parece acertada la separación entre:

- Altura de cabeceras enlazadas.
- Altura realmente validada.
- Estado provisional de la rama.
- Punta activa.
- Dependencias históricas.

Se conservan como máximo dos ramas pausadas durante quince minutos y se comprueba si todavía pueden reutilizarse.

También se reutilizan cuerpos disponibles localmente.

La solución respeta el objetivo original y evita mantener un número ilimitado de estados provisionales.

## 🟢 C05 — Paginación del historial

La implementación incorpora:

```go
MovementsPage()
LatestMovementsPage()
```

Con un máximo de 256 movimientos por página.

El cursor contiene información suficiente para comprobar la dirección, el sentido de consulta, la punta y la revisión del historial.

También se contempla la migración del índice anterior.

Esto mejora significativamente la utilidad del almacenamiento para una futura interfaz de usuario o API.

## 🟢 C06 — Ordenación incremental

La nueva implementación mediante registros de modificaciones y `mergeOrder()` evita muchas reconstrucciones completas innecesarias.

He comprobado mediante los benchmarks que las actualizaciones de vistas existentes pueden realizarse sin volver a ordenar todo el conjunto.

Mantener una reconstrucción completa cuando se acumulan demasiados cambios también me parece razonable.

---

# 6. Resultados generales de rendimiento y pruebas

He ejecutado, entre otros, los siguientes benchmarks:

| Benchmark | Resultado |
|---|---|
| `BenchmarkHistoryPersistence` | ✅ |
| `BenchmarkConcurrentAdmission` | ✅ |
| `BenchmarkOrderedViews` | ✅ |
| `BenchmarkHistoricalPasses` | ✅ |
| `BenchmarkBlockReception` | ✅ |

Las mediciones han sido breves y están destinadas a comprobar que las optimizaciones funcionan. Para sacar conclusiones definitivas sobre capacidad de producción serían necesarios ensayos más largos y controlados.

No he repetido en esta revisión el ensayo largo de cinco perfiles de 1.000 bloques ni una simulación física de pérdida de alimentación.

---

# 7. Observación sobre la estructura del ZIP

El archivo recibido contiene los 29 repositorios y sus directorios `.git`.

Sin embargo, faltan dos archivos que aparecían en el árbol que me enseñaste anteriormente:

- `./go.work`
- `./SHA256SUMS`

Esto no ha impedido verificar individualmente los módulos gracias a sus declaraciones `replace`.

Si pretendías entregar una copia completa de `galben-libs/`, comprobaría que ambos archivos se incluyan en el siguiente ZIP.

No lo contabilizo como un error funcional de las correcciones.

---

# 8. Qué haría a continuación

Antes de continuar con C08, D02, D03 y D04, resolvería estos asuntos pendientes.

| Orden | Identificador | Trabajo | Prioridad |
|---:|---|---|---|
| 1 | A06.1 | Permitir recuperar candidatos al reducir límites | Alta |
| 2 | A06.2 | Recuperar candidatos persistidos cuya confirmación se perdió | Alta |
| 3 | B05.1 | Eliminar las carreras detectadas en las pruebas Gossip | Media |
| 4 | B07.1 | Completar el tratamiento de escrituras inciertas | Alta |
| 5 | A04.1 | Verificar recuperación de espacio tras escrituras incompletas | Media |
| 6 | C07.1 | Conservar las mediciones y evaluar posteriormente la agrupación | Baja |

Después continuaría con las cuatro tareas que ya tenías pendientes.

# 9. Conclusión

**Aceptaría la mayor parte de los cambios realizados.** El código ha evolucionado favorablemente y las soluciones introducidas respetan en general los objetivos del plan.

No veo motivos para rehacer la arquitectura, recuperar los snapshots históricos, cambiar el consenso ni sustituir el sistema actual de almacenamiento.

Los dos problemas de A06 son los que más me preocupan porque he podido reproducirlos experimentalmente y afectan a la recuperación de bloques locales.

El fallo de B05 también debe corregirse para disponer de una suite limpia con el detector de carreras.

Por lo demás, considero que la revisión está bastante avanzada y que puede continuarse sobre esta misma base.

**No he modificado el proyecto entregado. Las pruebas adicionales las he realizado en una copia temporal independiente.**