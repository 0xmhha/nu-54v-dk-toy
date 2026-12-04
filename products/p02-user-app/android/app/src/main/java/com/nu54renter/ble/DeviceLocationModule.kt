package com.nu54renter.ble

import android.Manifest
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Build
import android.os.CancellationSignal
import android.os.Handler
import android.os.Looper
import androidx.core.content.ContextCompat
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import java.util.concurrent.atomic.AtomicBoolean

private const val maxTimeoutMs = 60_000L
private const val minTimeoutMs = 1_000L

/**
 * Reads one approximate position with the platform LocationManager only (no Play Services).
 * Nothing is stored or retained: every listener and timer is removed when the read ends.
 */
class DeviceLocationModule(private val context: ReactApplicationContext) : NativeDeviceLocationSpec(context) {
    private val main = Handler(Looper.getMainLooper())

    private fun granted(permission: String) =
        ContextCompat.checkSelfPermission(context, permission) == PackageManager.PERMISSION_GRANTED

    override fun getCurrentPosition(timeoutMs: Double, promise: Promise) {
        val coarse = granted(Manifest.permission.ACCESS_COARSE_LOCATION)
        val fine = granted(Manifest.permission.ACCESS_FINE_LOCATION)
        if (!coarse && !fine) {
            promise.reject("PERMISSION_DENIED", "Location permission is not granted")
            return
        }
        val manager = context.getSystemService(LocationManager::class.java)
        // The network provider needs only the approximate permission; GPS needs the precise one.
        val providers = listOf(LocationManager.NETWORK_PROVIDER, LocationManager.GPS_PROVIDER)
            .filter { name -> (name != LocationManager.GPS_PROVIDER || fine) && runCatching { manager.isProviderEnabled(name) }.getOrDefault(false) }
        if (manager == null || providers.isEmpty()) {
            promise.reject("UNAVAILABLE", "No location provider is enabled")
            return
        }
        val limit = if (timeoutMs.isFinite()) timeoutMs.toLong().coerceIn(minTimeoutMs, maxTimeoutMs) else maxTimeoutMs
        main.post { read(manager, providers, limit, promise) }
    }

    private fun read(manager: LocationManager, providers: List<String>, limit: Long, promise: Promise) {
        val done = AtomicBoolean(false)
        val cancels = mutableListOf<CancellationSignal>()
        val listeners = mutableListOf<LocationListener>()
        var failures = 0
        lateinit var timeout: Runnable

        fun cleanup() {
            main.removeCallbacks(timeout)
            cancels.forEach { runCatching { it.cancel() } }
            listeners.forEach { runCatching { manager.removeUpdates(it) } }
            cancels.clear()
            listeners.clear()
        }
        fun finish(location: Location?, code: String?) {
            if (!done.compareAndSet(false, true)) return
            cleanup()
            if (location != null) {
                promise.resolve(
                    """{"latitude":${location.latitude},"longitude":${location.longitude},"accuracyMeters":${if (location.hasAccuracy()) location.accuracy else 0f},"at":${location.time}}""",
                )
            } else {
                promise.reject(code ?: "UNAVAILABLE", if (code == "TIMEOUT") "Location read timed out" else "Location is unavailable")
            }
        }
        fun miss() { if (++failures >= providers.size) finish(null, "UNAVAILABLE") }

        timeout = Runnable { finish(null, "TIMEOUT") }
        main.postDelayed(timeout, limit)
        try {
            for (name in providers) {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    val signal = CancellationSignal()
                    cancels += signal
                    manager.getCurrentLocation(name, signal, ContextCompat.getMainExecutor(context)) { location ->
                        if (location != null) finish(location, null) else miss()
                    }
                } else {
                    val listener = object : LocationListener {
                        override fun onLocationChanged(location: Location) = finish(location, null)
                        @Deprecated("Deprecated in Java")
                        override fun onStatusChanged(provider: String?, status: Int, extras: android.os.Bundle?) = Unit
                        override fun onProviderEnabled(provider: String) = Unit
                        override fun onProviderDisabled(provider: String) = miss()
                    }
                    listeners += listener
                    @Suppress("DEPRECATION")
                    manager.requestSingleUpdate(name, listener, Looper.getMainLooper())
                }
            }
        } catch (_: SecurityException) {
            finish(null, "PERMISSION_DENIED")
        } catch (_: Exception) {
            finish(null, "UNAVAILABLE")
        }
    }

    override fun invalidate() {
        main.removeCallbacksAndMessages(null)
        super.invalidate()
    }
}
