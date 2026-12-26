package io.github.sipocheno.ediary

import android.content.Context
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.work.CoroutineWorker
import androidx.work.WorkerParameters
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/**
 * Periodic background sync worker powered by Android WorkManager.
 * Calls the local ediary sync-all endpoint when the Go runtime is active and posts
 * native notifications on new grades or teacher remarks.
 */
class SyncWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result = withContext(Dispatchers.IO) {
        val prefs = applicationContext.getSharedPreferences("ediary_bg", Context.MODE_PRIVATE)
        if (prefs.getBoolean("offline_mode", false)) {
            return@withContext Result.success()
        }
        val baseUrl = prefs.getString("base_url", "").orEmpty().trimEnd('/')
        val token = prefs.getString("token", "").orEmpty()
        if (baseUrl.isEmpty()) {
            return@withContext Result.success()
        }
        return@withContext try {
            val conn = (URL("$baseUrl/api/v1/providers/sync-all").openConnection() as HttpURLConnection).apply {
                requestMethod = "POST"
                connectTimeout = 8_000
                readTimeout = 25_000
                if (token.isNotEmpty()) {
                    setRequestProperty("Authorization", "Bearer $token")
                }
            }
            val code = conn.responseCode
            val body = if (code in 200..299) {
                conn.inputStream.bufferedReader().use { it.readText() }
            } else {
                ""
            }
            conn.disconnect()
            if (body.isNotEmpty()) {
                val json = JSONObject(body)
                val newGrades = json.optInt("new_grades", 0)
                val newRemarks = json.optInt("new_remarks", 0)
                if (newGrades > 0) {
                    showNotification(
                        applicationContext,
                        CH_GRADES,
                        1001,
                        "ediary — новые оценки",
                        "Добавлено новых оценок: $newGrades",
                    )
                }
                if (newRemarks > 0) {
                    showNotification(
                        applicationContext,
                        CH_REMARKS,
                        1002,
                        "ediary — замечания",
                        "Новых замечаний: $newRemarks",
                    )
                }
            }
            Result.success()
        } catch (_: Throwable) {
            Result.retry()
        }
    }

    companion object {
        const val CH_GRADES = "ediary_grades"
        const val CH_REMARKS = "ediary_remarks"

        fun showNotification(context: Context, channelId: String, id: Int, title: String, body: String) {
            val notif = NotificationCompat.Builder(context, channelId)
                .setSmallIcon(android.R.drawable.ic_dialog_info)
                .setContentTitle(title)
                .setContentText(body)
                .setAutoCancel(true)
                .build()
            try {
                NotificationManagerCompat.from(context).notify(id, notif)
            } catch (_: SecurityException) {
                // POST_NOTIFICATIONS denied by user
            }
        }
    }
}
