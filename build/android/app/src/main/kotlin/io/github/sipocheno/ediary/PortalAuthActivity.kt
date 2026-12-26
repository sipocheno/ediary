package io.github.sipocheno.ediary

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.TypedValue
import android.view.Gravity
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat

/**
 * In-app persistent WebView for direct ESIA / Gosuslugi / school portal sign-in on Android.
 * Persists cookies across app restarts and captures HttpOnly session tokens without a PC.
 */
class PortalAuthActivity : AppCompatActivity() {

    private lateinit var authWebView: WebView
    private val handler = Handler(Looper.getMainLooper())
    private var finished = false
    private var providerId = "spb"
    private var domainHint = ""
    private var pollRunnable: Runnable? = null

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)

        val url = intent.getStringExtra(EXTRA_URL) ?: return finish()
        providerId = intent.getStringExtra(EXTRA_PROVIDER).orEmpty().ifBlank { "spb" }
        domainHint = intent.getStringExtra(EXTRA_DOMAIN).orEmpty()

        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.parseColor("#141415"))
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
        }

        val bar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(Color.parseColor("#1b1b1d"))
            setPadding(dp(12), dp(8), dp(12), dp(8))
        }

        val closeBtn = Button(this).apply {
            text = "Закрыть"
            isAllCaps = false
            setTextColor(Color.parseColor("#ececed"))
            setBackgroundColor(Color.TRANSPARENT)
            setOnClickListener {
                setResult(Activity.RESULT_CANCELED)
                finish()
            }
        }
        val title = TextView(this).apply {
            text = "Вход в дневник"
            setTextColor(Color.parseColor("#ececed"))
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val doneBtn = Button(this).apply {
            text = "Готово"
            isAllCaps = false
            setTextColor(Color.parseColor("#58a88a"))
            setBackgroundColor(Color.TRANSPARENT)
            setOnClickListener {
                deliverCookies(authWebView.url.orEmpty())
            }
        }
        bar.addView(closeBtn)
        bar.addView(title)
        bar.addView(doneBtn)

        val cm = CookieManager.getInstance()
        cm.setAcceptCookie(true)

        authWebView = WebView(this).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                0,
                1f,
            )
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.userAgentString = settings.userAgentString
            cm.setAcceptThirdPartyCookies(this, true)
            webChromeClient = WebChromeClient()
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView?, loadedUrl: String?) {
                    super.onPageFinished(view, loadedUrl)
                    val target = loadedUrl ?: return
                    tryCompleteFromCookies(target)
                }
            }
        }

        root.addView(bar)
        root.addView(authWebView)
        setContentView(root)

        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime(),
            )
            v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }

        // Poll cookies briefly in case the portal writes an HttpOnly JWT via XHR/fetch after redirect.
        pollRunnable = object : Runnable {
            override fun run() {
                if (!finished) {
                    val cur = authWebView.url.orEmpty()
                    if (cur.isNotBlank()) {
                        tryCompleteFromCookies(cur)
                    }
                    handler.postDelayed(this, 1200L)
                }
            }
        }
        handler.postDelayed(pollRunnable!!, 1500L)
        authWebView.loadUrl(url)
    }

    private fun collectCookies(loadedUrl: String): String {
        val cm = CookieManager.getInstance()
        val urls = linkedSetOf(loadedUrl)
        if (domainHint.isNotBlank()) {
            urls += "https://$domainHint"
        }
        when (providerId) {
            "spb" -> {
                urls += "https://dnevnik2.petersburgedu.ru"
                urls += "https://petersburgedu.ru"
            }
            "mes" -> {
                urls += "https://school.mos.ru"
                urls += "https://myschool.mosreg.ru"
            }
            "dnevnikru" -> urls += "https://dnevnik.ru"
            "eljur" -> urls += "https://eljur.ru"
            "netcity" -> urls += "https://dnevnik.egov66.ru"
        }
        val merged = linkedMapOf<String, String>()
        for (u in urls) {
            val raw = cm.getCookie(u).orEmpty()
            for (part in raw.split(";")) {
                val trimmed = part.trim()
                val eq = trimmed.indexOf('=')
                if (eq > 0) {
                    val k = trimmed.substring(0, eq).trim()
                    val v = trimmed.substring(eq + 1).trim()
                    if (k.isNotEmpty() && v.isNotEmpty()) {
                        merged[k] = v
                    }
                }
            }
        }
        return merged.entries.joinToString("; ") { "${it.key}=${it.value}" }
    }

    private fun hasSessionToken(cookies: String): Boolean {
        val low = cookies.lowercase()
        return low.contains("x-jwt-token=") ||
            low.contains("aupd_token=") ||
            low.contains("token=") ||
            low.contains("dnevnik_auth=") ||
            low.contains("jwt=")
    }

    private fun tryCompleteFromCookies(loadedUrl: String) {
        if (finished) return
        val onPortal = domainHint.isBlank() ||
            loadedUrl.contains(domainHint, ignoreCase = true) ||
            loadedUrl.contains("petersburgedu.ru", ignoreCase = true) ||
            loadedUrl.contains("mos.ru", ignoreCase = true) ||
            loadedUrl.contains("mosreg.ru", ignoreCase = true)
        if (!onPortal) return
        val cookies = collectCookies(loadedUrl)
        if (hasSessionToken(cookies)) {
            deliverCookies(loadedUrl, cookies)
        }
    }

    private fun deliverCookies(loadedUrl: String, prebuiltCookies: String? = null) {
        if (finished) return
        finished = true
        pollRunnable?.let { handler.removeCallbacks(it) }
        val cm = CookieManager.getInstance()
        cm.flush()
        val cookies = prebuiltCookies ?: collectCookies(loadedUrl)
        setResult(
            Activity.RESULT_OK,
            Intent().apply {
                putExtra(RESULT_PROVIDER, providerId)
                putExtra(RESULT_COOKIES, cookies)
                putExtra(RESULT_URL, loadedUrl)
            },
        )
        finish()
    }

    @Suppress("OVERRIDE_DEPRECATION")
    override fun onBackPressed() {
        if (::authWebView.isInitialized && authWebView.canGoBack()) {
            authWebView.goBack()
            return
        }
        setResult(Activity.RESULT_CANCELED)
        @Suppress("DEPRECATION")
        super.onBackPressed()
    }

    override fun onDestroy() {
        pollRunnable?.let { handler.removeCallbacks(it) }
        if (::authWebView.isInitialized) {
            authWebView.destroy()
        }
        super.onDestroy()
    }

    private fun dp(v: Int): Int =
        TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v.toFloat(), resources.displayMetrics).toInt()

    companion object {
        const val EXTRA_PROVIDER = "portal_provider"
        const val EXTRA_URL = "portal_url"
        const val EXTRA_DOMAIN = "portal_domain"
        const val RESULT_PROVIDER = "provider"
        const val RESULT_COOKIES = "cookies"
        const val RESULT_URL = "url"
    }
}
