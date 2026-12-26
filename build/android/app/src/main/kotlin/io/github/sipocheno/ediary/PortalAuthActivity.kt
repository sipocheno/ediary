package io.github.sipocheno.ediary

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.SharedPreferences
import android.graphics.Color
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.TypedValue
import android.view.Gravity
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebChromeClient
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import org.json.JSONObject

/**
 * In-app persistent WebView for direct ESIA / Gosuslugi / school portal sign-in on Android.
 * Persists cookies (including esia.gosuslugi.ru SSO cookies) across restarts and flushes
 * them promptly so "Sign in again" bounces straight back into the logged-in diary.
 */
class PortalAuthActivity : AppCompatActivity() {

    private lateinit var authWebView: WebView
    private val handler = Handler(Looper.getMainLooper())
    private var finished = false
    private var providerId = "spb"
    private var domainHint = ""
    private var ignoredTokens: Set<String> = emptySet()
    private var pollRunnable: Runnable? = null

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)

        val url = intent.getStringExtra(EXTRA_URL) ?: return finish()
        val parsedUrl = android.net.Uri.parse(url)
        if (!"https".equals(parsedUrl.scheme, ignoreCase = true)) {
            setResult(Activity.RESULT_CANCELED)
            finish()
            return
        }
        providerId = intent.getStringExtra(EXTRA_PROVIDER).orEmpty().ifBlank { "spb" }
        domainHint = intent.getStringExtra(EXTRA_DOMAIN).orEmpty()
        ignoredTokens = intent.getStringExtra(EXTRA_IGNORE_TOKENS)
            .orEmpty()
            .split(",")
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .toSet()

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
        restorePersistedCookies(this, cm)

        authWebView = WebView(this).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                0,
                1f,
            )
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            settings.mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            settings.cacheMode = WebSettings.LOAD_DEFAULT
            cm.setAcceptThirdPartyCookies(this, true)
            webChromeClient = WebChromeClient()
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView?, loadedUrl: String?) {
                    super.onPageFinished(view, loadedUrl)
                    val target = loadedUrl ?: return
                    persistAllAuthCookies(this@PortalAuthActivity, cm, providerId, domainHint)
                    cm.flush()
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

        onBackPressedDispatcher.addCallback(
            this,
            object : OnBackPressedCallback(true) {
                override fun handleOnBackPressed() {
                    if (::authWebView.isInitialized && authWebView.canGoBack()) {
                        authWebView.goBack()
                        return
                    }
                    setResult(Activity.RESULT_CANCELED)
                    finish()
                }
            },
        )

        // Poll cookies briefly in case the portal writes an HttpOnly JWT via XHR/fetch after redirect.
        pollRunnable = object : Runnable {
            override fun run() {
                if (!finished) {
                    val cur = authWebView.url.orEmpty()
                    if (cur.isNotBlank()) {
                        tryCompleteFromCookies(cur)
                    }
                    handler.postDelayed(this, 1000L)
                }
            }
        }
        handler.postDelayed(pollRunnable!!, 1200L)
        authWebView.loadUrl(url)
    }

    private fun collectCookies(loadedUrl: String): String {
        val cm = CookieManager.getInstance()
        val urls = linkedSetOf(loadedUrl)
        if (domainHint.isNotBlank()) {
            urls += "https://$domainHint"
        }
        urls += portalUrlsFor(providerId)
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

    private fun hasFreshSessionToken(cookies: String): Boolean {
        for (part in cookies.split(";")) {
            val trimmed = part.trim()
            val eq = trimmed.indexOf('=')
            if (eq <= 0) continue
            val k = trimmed.substring(0, eq).trim().lowercase()
            val v = trimmed.substring(eq + 1).trim()
            if (v.isEmpty()) continue
            val isTokenKey = k == "x-jwt-token" ||
                k == "aupd_token" ||
                k == "token" ||
                k == "dnevnik_auth" ||
                k == "jwt"
            if (isTokenKey && !ignoredTokens.contains(v)) {
                return true
            }
        }
        return false
    }

    private fun isAllowedPortalHost(urlStr: String): Boolean {
        val host = android.net.Uri.parse(urlStr).host?.lowercase().orEmpty()
        if (host.isEmpty()) return false
        val allowedSuffixes = mutableListOf(
            "petersburgedu.ru",
            "mos.ru",
            "mosreg.ru",
            "dnevnik.ru",
            "eljur.ru",
            "egov66.ru",
        )
        if (domainHint.isNotBlank()) {
            allowedSuffixes.add(domainHint.lowercase().trimStart('.'))
        }
        return allowedSuffixes.any { suf -> host == suf || host.endsWith(".$suf") }
    }

    private fun tryCompleteFromCookies(loadedUrl: String) {
        if (finished) return
        if (!isAllowedPortalHost(loadedUrl)) return
        val cookies = collectCookies(loadedUrl)
        if (hasFreshSessionToken(cookies)) {
            deliverCookies(loadedUrl, cookies)
        }
    }

    private fun deliverCookies(loadedUrl: String, prebuiltCookies: String? = null) {
        if (finished) return
        finished = true
        pollRunnable?.let { handler.removeCallbacks(it) }
        val cm = CookieManager.getInstance()
        persistAllAuthCookies(this, cm, providerId, domainHint)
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

    override fun onPause() {
        val cm = CookieManager.getInstance()
        persistAllAuthCookies(this, cm, providerId, domainHint)
        cm.flush()
        super.onPause()
    }

    override fun onDestroy() {
        pollRunnable?.let { handler.removeCallbacks(it) }
        CookieManager.getInstance().flush()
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
        const val EXTRA_IGNORE_TOKENS = "portal_ignore_tokens"
        const val RESULT_PROVIDER = "provider"
        const val RESULT_COOKIES = "cookies"
        const val RESULT_URL = "url"

        private const val COOKIE_PREFS = "ediary_portal_cookies"
        private const val COOKIE_JAR_KEY = "jar_json"

        private val ESIA_URLS = listOf(
            "https://esia.gosuslugi.ru",
            "https://www.gosuslugi.ru",
            "https://gosuslugi.ru",
            "https://lk.gosuslugi.ru",
        )

        fun portalUrlsFor(providerId: String): List<String> = when (providerId) {
            "spb" -> listOf("https://dnevnik2.petersburgedu.ru", "https://petersburgedu.ru")
            "mes" -> listOf("https://school.mos.ru", "https://myschool.mosreg.ru")
            "dnevnikru" -> listOf("https://dnevnik.ru")
            "eljur" -> listOf("https://eljur.ru")
            "netcity" -> listOf("https://dnevnik.egov66.ru")
            else -> emptyList()
        }

        private fun openCookiePrefs(context: Context): SharedPreferences = try {
            val masterKey = MasterKey.Builder(context)
                .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                .build()
            EncryptedSharedPreferences.create(
                context,
                COOKIE_PREFS,
                masterKey,
                EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
            )
        } catch (_: Throwable) {
            context.getSharedPreferences(COOKIE_PREFS, Context.MODE_PRIVATE)
        }

        @JvmStatic
        fun persistAllAuthCookies(context: Context, cm: CookieManager, providerId: String, domainHint: String) {
            try {
                val prefs = openCookiePrefs(context)
                val existing = try {
                    JSONObject(prefs.getString(COOKIE_JAR_KEY, "{}") ?: "{}")
                } catch (_: Throwable) {
                    JSONObject()
                }
                val urls = linkedSetOf<String>()
                urls += ESIA_URLS
                urls += portalUrlsFor(providerId)
                if (domainHint.isNotBlank()) urls += "https://$domainHint"
                for (u in urls) {
                    val raw = cm.getCookie(u)
                    if (!raw.isNullOrBlank()) {
                        existing.put(u, raw)
                    } else {
                        existing.remove(u)
                    }
                }
                prefs.edit().putString(COOKIE_JAR_KEY, existing.toString()).apply()
            } catch (_: Throwable) {
                // ignore cookie persistence failure
            }
        }

        @JvmStatic
        fun restorePersistedCookies(context: Context, cm: CookieManager) {
            try {
                val rawJson = openCookiePrefs(context).getString(COOKIE_JAR_KEY, null) ?: return
                val jar = JSONObject(rawJson)
                val keys = jar.keys()
                while (keys.hasNext()) {
                    val url = keys.next()
                    val existing = cm.getCookie(url).orEmpty()
                    val saved = jar.optString(url, "")
                    if (saved.isBlank()) continue
                    val haveNames = existing.split(";")
                        .mapNotNull { it.trim().substringBefore('=', "").lowercase().takeIf(String::isNotEmpty) }
                        .toSet()
                    for (pair in saved.split(";")) {
                        val trimmed = pair.trim()
                        val eq = trimmed.indexOf('=')
                        if (eq <= 0) continue
                        val name = trimmed.substring(0, eq).trim().lowercase()
                        if (!haveNames.contains(name)) {
                            cm.setCookie(url, "$trimmed; Secure; Path=/")
                        }
                    }
                }
                cm.flush()
            } catch (_: Throwable) {
                // ignore restore error
            }
        }

        @JvmStatic
        fun clearAllCookies(context: Context) {
            try {
                openCookiePrefs(context).edit().remove(COOKIE_JAR_KEY).apply()
            } catch (_: Throwable) {
            }
            val cm = CookieManager.getInstance()
            cm.removeAllCookies(null)
            cm.flush()
        }

        @JvmStatic
        fun collectSavedPortalCookies(context: Context, providerId: String, domainHint: String): String {
            val cm = CookieManager.getInstance()
            cm.setAcceptCookie(true)
            restorePersistedCookies(context, cm)
            val urls = linkedSetOf<String>()
            if (domainHint.isNotBlank()) urls += "https://$domainHint"
            urls += portalUrlsFor(providerId)
            val merged = linkedMapOf<String, String>()
            for (u in urls) {
                val raw = cm.getCookie(u).orEmpty()
                for (part in raw.split(";")) {
                    val trimmed = part.trim()
                    val eq = trimmed.indexOf('=')
                    if (eq > 0) {
                        val k = trimmed.substring(0, eq).trim()
                        val v = trimmed.substring(eq + 1).trim()
                        if (k.isNotEmpty() && v.isNotEmpty()) merged[k] = v
                    }
                }
            }
            return merged.entries.joinToString("; ") { "${it.key}=${it.value}" }
        }
    }
}
