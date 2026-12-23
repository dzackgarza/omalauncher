package dev.omalauncher.linux

enum class BackgroundPolicy {
    Off,
    Scheduled,
    Always;

    fun schedule(installed: Boolean, stopped: Boolean) = this != Off && installed && !stopped

    fun restore(installed: Boolean, stopped: Boolean) = this == Always && installed && !stopped

    fun supervise(installed: Boolean, stopped: Boolean, interactive: Boolean, foreground: Boolean) =
        installed && !stopped && (interactive || (this == Always && foreground))

    fun keepAwake(installed: Boolean, stopped: Boolean, foreground: Boolean, ready: Boolean) =
        restore(installed, stopped) && foreground && ready

    fun afterExit(exit: LinuxExit?, stopped: Boolean): BackgroundPolicy =
        if (!stopped && this == Always && exit?.withdraws == true) Scheduled else this
}

data class LinuxExit(
    val process: String,
    val timestamp: Long,
    val userRequested: Boolean,
    val description: String?,
) {
    private val reason = description?.takeIf { it.startsWith('[') && ']' in it }?.substringBefore(']')?.drop(1)

    val ambiguous get() = userRequested && reason !in knownReasons
    val withdraws get() = userRequested && (ambiguous || reason == "STOP APP" || reason == "FORCE STOP")

    companion object {
        private val knownReasons = setOf("STOP APP", "FORCE STOP", "REMOVE TASK", "PACKAGE UPDATE", "KILL BACKGROUND")

        fun latest(exits: List<LinuxExit>, main: String, consumed: Long, chosen: Long) =
            exits.filter { it.process == main && it.timestamp > consumed && it.timestamp > chosen }.maxByOrNull { it.timestamp }
    }
}
