package io.github.sipocheno.ediary

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Intent
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.appcompat.app.AppCompatActivity

/**
 * Persistent WebView dialog for direct ESIA / Gosuslugi / school portal sign-in on Android.
 * Persists cookies across app restarts and captures HttpOnly session tokens without a PC.
 */
class PortalAuthActivity : AppCompatActivity() {

    private lateinit var authWebView: WebView

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val url = intent.getStringExtra(EXTRA_URL) ?: return finish()
        val domainHint = intent.getStringExtra(EXTRA_DOMAIN).orEmpty()

        val cm = CookieManager.getInstance()
        cm.setAcceptCookie(true)

        authWebView = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.databaseEnabled = true
            cm.setAcceptThirdPartyCookies(this, true)
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView?, loadedUrl: String?) {
                    super.onPageFinished(view, loadedUrl)
                    val target = loadedUrl ?: return
                    val cookies = cm.getCookie(target).orEmpty()
                    val matched = domainHint.isNotBlank() && target.contains(domainHint, ignoreCase = true)
                    if (matched && (cookies.contains("X-JWT-Token=") || cookies.contains("aupd_token=") || cookies.contains("token="))) {
                        cm.flush()
                        setResult(
                            Activity.RESULT_OK,
                            Intent().apply {
                                putExtra(RESULT_COOKIES, cookies)
                                putExtra(RESULT_URL, target)
                            },
                        )
                        finish()
                    }
                }
            }
        }
        setContentView(authWebView)
        authWebView.loadUrl(url)
    }

    companion object {
        const val EXTRA_URL = "portal_url"
        const val EXTRA_DOMAIN = "portal_domain"
        const val RESULT_COOKIES = "cookies"
        const val RESULT_URL = "url"
    }
}
