package app.styli.ink

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo

const val ATRIUM_SERVICE_TYPE = "_styli._tcp."

private const val MAX_SERVICE_NAME_BYTES = 63

/** Trimmed name, or a fallback when blank, capped at 63 UTF-8 bytes on a code point boundary. */
fun atriumServiceName(name: String): String {
    val trimmed = name.trim()
    val base = if (trimmed.isEmpty()) "Styli" else trimmed
    var bytes = 0
    val out = StringBuilder()
    var i = 0
    while (i < base.length) {
        val codePoint = base.codePointAt(i)
        val chars = Character.charCount(codePoint)
        val size = base.substring(i, i + chars).toByteArray(Charsets.UTF_8).size
        if (bytes + size > MAX_SERVICE_NAME_BYTES) break
        bytes += size
        out.appendCodePoint(codePoint)
        i += chars
    }
    return out.toString()
}

fun atriumTxtRecords(keyId: String, name: String): Map<String, String> =
    mapOf("id" to keyId, "name" to atriumServiceName(name))

class AtriumAnnounce(private val context: Context) {
    private var listener: NsdManager.RegistrationListener? = null

    fun start(name: String, keyId: String, port: Int) {
        stop()
        try {
            val nsdManager = context.getSystemService(Context.NSD_SERVICE) as? NsdManager ?: return
            val info = NsdServiceInfo().apply {
                serviceName = atriumServiceName(name)
                serviceType = ATRIUM_SERVICE_TYPE
                this.port = port
                setAttribute("id", keyId)
                setAttribute("name", atriumServiceName(name))
            }
            val registration = object : NsdManager.RegistrationListener {
                override fun onServiceRegistered(serviceInfo: NsdServiceInfo) {}
                override fun onRegistrationFailed(serviceInfo: NsdServiceInfo, errorCode: Int) {}
                override fun onServiceUnregistered(serviceInfo: NsdServiceInfo) {}
                override fun onUnregistrationFailed(serviceInfo: NsdServiceInfo, errorCode: Int) {}
            }
            nsdManager.registerService(info, NsdManager.PROTOCOL_DNS_SD, registration)
            listener = registration
        } catch (t: Throwable) {
            listener = null
        }
    }

    fun stop() {
        val active = listener ?: return
        listener = null
        try {
            val nsdManager = context.getSystemService(Context.NSD_SERVICE) as? NsdManager
            nsdManager?.unregisterService(active)
        } catch (t: Throwable) {
        }
    }
}
