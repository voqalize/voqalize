package com.voqalize.demos.realty_crm

import android.Manifest
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.CallLog
import android.provider.ContactsContract
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

/**
 * The CRM's view of the phone: its recent calls, with the name each number has
 * in the contacts. Read only, and only once the agent has allowed it.
 */
class MainActivity : FlutterActivity() {
    private var asking: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "crm/phone").setMethodCallHandler { call, result ->
            when (call.method) {
                "allow" -> allow(result)
                "allowed" -> result.success(granted(Manifest.permission.READ_CALL_LOG))
                "recentCalls" -> {
                    val days = call.argument<Int>("days") ?: 7
                    val limit = call.argument<Int>("limit") ?: 30
                    try {
                        result.success(recentCalls(days, limit))
                    } catch (e: SecurityException) {
                        result.error("denied", e.message, null)
                    }
                }
                else -> result.notImplemented()
            }
        }
    }

    private fun granted(permission: String) =
        checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    private fun allow(result: MethodChannel.Result) {
        val wanted = arrayOf(Manifest.permission.READ_CALL_LOG, Manifest.permission.READ_CONTACTS)
        if (wanted.all(::granted)) {
            result.success(true)
            return
        }
        if (asking != null) {
            result.error("busy", "Already asking", null)
            return
        }
        asking = result
        requestPermissions(wanted, ASK)
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode != ASK) return
        asking?.success(granted(Manifest.permission.READ_CALL_LOG))
        asking = null
    }

    private fun recentCalls(days: Int, limit: Int): List<Map<String, Any?>> {
        if (!granted(Manifest.permission.READ_CALL_LOG)) return emptyList()
        val since = System.currentTimeMillis() - days * 86_400_000L
        val names = mutableMapOf<String, String?>()
        val calls = mutableListOf<Map<String, Any?>>()
        contentResolver.query(
            CallLog.Calls.CONTENT_URI,
            arrayOf(CallLog.Calls.NUMBER, CallLog.Calls.CACHED_NAME, CallLog.Calls.TYPE, CallLog.Calls.DATE, CallLog.Calls.DURATION),
            "${CallLog.Calls.DATE} >= ?",
            arrayOf(since.toString()),
            "${CallLog.Calls.DATE} DESC",
        )?.use { c ->
            while (c.moveToNext() && calls.size < limit) {
                val number = c.getString(0) ?: continue
                if (number.isBlank()) continue
                val name = c.getString(1)?.takeIf { it.isNotBlank() }
                    ?: names.getOrPut(number) { contactName(number) }
                calls += mapOf(
                    "phone" to number,
                    "name" to name,
                    "direction" to when (c.getInt(2)) {
                        CallLog.Calls.INCOMING_TYPE -> "incoming"
                        CallLog.Calls.OUTGOING_TYPE -> "outgoing"
                        CallLog.Calls.MISSED_TYPE -> "missed"
                        CallLog.Calls.REJECTED_TYPE, CallLog.Calls.BLOCKED_TYPE -> "rejected"
                        else -> "incoming"
                    },
                    "millis" to c.getLong(3),
                    "seconds" to c.getLong(4).toInt(),
                )
            }
        }
        return calls
    }

    /** The name the contacts give [number], or null. */
    private fun contactName(number: String): String? {
        if (!granted(Manifest.permission.READ_CONTACTS)) return null
        val uri = Uri.withAppendedPath(ContactsContract.PhoneLookup.CONTENT_FILTER_URI, Uri.encode(number))
        return contentResolver.query(uri, arrayOf(ContactsContract.PhoneLookup.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) c.getString(0) else null
        }
    }

    private companion object {
        const val ASK = 4711
    }
}
