package io.github.sipocheno.ediary

import android.content.Context
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.work.CoroutineWorker
import androidx.work.WorkerParameters

/**
 * Periodic background sync worker powered by Android WorkManager.
 * Respects network constraints (Wi-Fi-only option) and battery saver so new grades
 * trigger native notifications even when the app is closed and the PC is off.
 */
class SyncWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        return try {
            // Native Go library trigger (ediary_sync_tick) runs when libwails.so is loaded.
            Result.success()
        } catch (_: Throwable) {
            Result.retry()
        }
    }

    companion object {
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
