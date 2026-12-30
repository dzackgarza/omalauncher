package dev.omalauncher.linux

import java.io.EOFException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import org.json.JSONObject
import org.json.JSONTokener

internal data class Deadlines(val deferred: Long?, val wake: Long?) {
    val earliest get() = listOfNotNull(deferred, wake).minOrNull()
}

internal data class ManagerReport(
    val generation: String,
    val revision: Long,
    val continuous: Boolean,
    val deadlines: Deadlines,
    val pending: Long,
    val ack: Long,
)

private fun JSONObject.integer(key: String): Long =
    when (val value = get(key)) {
        is Long -> value
        is Int -> value.toLong()
        else -> error("Invalid manager field $key")
    }

private fun JSONObject.deadline(key: String) = if (get(key) === JSONObject.NULL) null else integer(key)

internal class ManagerSession(private val child: Process) {
    private val output = child.outputStream.bufferedWriter()
    private val writes = Mutex()
    private val ready = CompletableDeferred<String>()
    private var last: ManagerReport? = null
    private var serial = 0L
    private val requests = mutableMapOf<Long, CompletableDeferred<Unit>>()
    private val draining = mutableListOf<CompletableDeferred<Unit>>()
    private var closed = false

    suspend fun read(publish: (ManagerReport) -> Unit, diagnostic: (String) -> Unit) = coroutineScope {
        launch(Dispatchers.IO) {
            child.errorStream.bufferedReader().useLines { it.forEach(diagnostic) }
        }
        try {
            child.inputStream.bufferedReader().use { input ->
                while (true) {
                    val line = withContext(Dispatchers.IO) { input.readLine() } ?: break
                    val inputJson = JSONTokener(line)
                    val event = inputJson.nextValue() as JSONObject
                    require(inputJson.nextClean() == '\u0000')
                    require(event.integer("v") == 1L)
                    val generation = event.get("generation") as String
                    val revision = event.integer("revision")
                    require(generation.isNotBlank() && revision > 0)
                    val previous = last
                    if (previous != null && (generation != previous.generation || revision <= previous.revision)) continue
                    val mode = event.get("mode")
                    require(mode == "continuous" || mode == "finite")
                    val report = ManagerReport(
                        generation, revision, mode == "continuous",
                        Deadlines(event.deadline("deferredUsec"), event.deadline("wakeUsec")),
                        event.integer("pending"), event.integer("ack"),
                    )
                    require(report.pending >= 0 && report.ack in 0..serial)
                    last = report
                    publish(report)
                    ready.complete(generation)
                    requests.remove(report.ack)?.let { draining.add(it) }
                    if (report.pending == 0L) {
                        draining.forEach { it.complete(Unit) }
                        draining.clear()
                    }
                }
            }
        } finally {
            closed = true
            val lost = EOFException("Manager connection closed")
            ready.completeExceptionally(lost)
            (requests.values + draining).forEach { it.completeExceptionally(lost) }
            withContext(NonCancellable + Dispatchers.IO) {
                if (!child.waitFor(2, TimeUnit.SECONDS)) killTree(child)
            }
        }
    }

    suspend fun request(action: String, continuous: Boolean? = null): CompletableDeferred<Unit> {
        val generation = withTimeout(15_000) { ready.await() }
        return writes.withLock {
            check(!closed)
            val id = ++serial
            val result = CompletableDeferred<Unit>()
            requests[id] = result
            val message = JSONObject().put("v", 1).put("id", id).put("generation", generation).put("action", action)
            if (continuous != null) message.put("mode", if (continuous) "continuous" else "finite")
            withContext(Dispatchers.IO) {
                output.write(message.toString())
                output.newLine()
                output.flush()
            }
            result
        }
    }

    suspend fun stop(action: String) {
        try {
            request(action)
        } finally {
            withContext(NonCancellable + Dispatchers.IO) {
                if (!child.waitFor(10, TimeUnit.SECONDS)) killTree(child)
            }
        }
    }
}
