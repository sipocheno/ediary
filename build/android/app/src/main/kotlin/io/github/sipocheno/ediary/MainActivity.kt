package io.github.sipocheno.ediary

import android.Manifest
import android.annotation.SuppressLint
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.WebSettings
import android.webkit.WebView
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import java.util.concurrent.TimeUnit

class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView

    private val notificationPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { _ -> }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        createNotificationChannels()
        requestNotificationPermissionIfNeeded()
        scheduleBackgroundSync(intervalMinutes = 30, wifiOnly = false)

        webView = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.databaseEnabled = true
            settings.cacheMode = WebSettings.LOAD_DEFAULT
            settings.allowFileAccess = false
            settings.setSupportZoom(false)
            overScrollMode = WebView.OVER_SCROLL_NEVER
            CookieManager.getInstance().setAcceptCookie(true)
            CookieManager.getInstance().setAcceptThirdPartyCookies(this, false)
        }
        setContentView(webView)

        // Apply safe-area insets to the root WebView so system bars and IME never cover content.
        ViewCompat.setOnApplyWindowInsetsListener(webView) { v, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime())
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }

        // Delegate Android hardware Back / gesture to JS before exiting app.
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                webView.evaluateJavascript("Boolean(window.__ediaryHandleBack && window.__ediaryHandleBack())") { res ->
                    if (res != "true") {
                        moveTaskToBack(true)
                    }
                }
            }
        })

        // Wails v3 native library load (libwails.so compiled via GOOS=android CGO_ENABLED=1).
        try {
            System.loadLibrary("wails")
        } catch (_: UnsatisfiedLinkError) {
            // Allows previewing layout before native Go library is bundled.
        }
    }

    private fun createNotificationChannels() {
        val nm = getSystemService(NotificationManager::class.java) ?: return
        val channels = listOf(
            NotificationChannel(CH_GRADES, "Новые оценки", NotificationManager.IMPORTANCE_DEFAULT),
            NotificationChannel(CH_REMARKS, "Замечания", NotificationManager.IMPORTANCE_DEFAULT),
            NotificationChannel(CH_REMINDERS, "Напоминания о ДЗ и уроках", NotificationManager.IMPORTANCE_LOW),
        )
        nm.createNotificationChannels(channels)
    }

    private fun requestNotificationPermissionIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
    }

    fun openPortalAuth(url: String, domainHint: String) {
        startActivity(
            Intent(this, PortalAuthActivity::class.java).apply {
                putExtra(PortalAuthActivity.EXTRA_URL, url)
                putExtra(PortalAuthActivity.EXTRA_DOMAIN, domainHint)
            },
        )
    }

    fun scheduleBackgroundSync(intervalMinutes: Long, wifiOnly: Boolean) {
        val constraints = Constraints.Builder()
            .setRequiredNetworkType(if (wifiOnly) NetworkType.UNMETERED else NetworkType.CONNECTED)
            .setRequiresBatteryNotLow(true)
            .build()
        val req = PeriodicWorkRequestBuilder<SyncWorker>(
            intervalMinutes.coerceAtLeast(15L),
            TimeUnit.MINUTES,
        )
            .setConstraints(constraints)
            .build()
        WorkManager.getInstance(applicationContext).enqueueUniquePeriodicWork(
            "ediary_bg_sync",
            ExistingPeriodicWorkPolicy.UPDATE,
            req,
        )
    }

    companion object {
        const val CH_GRADES = "ediary_grades"
        const val CH_REMARKS = "ediary_remarks"
        const val CH_REMINDERS = "ediary_reminders"
    }
}
