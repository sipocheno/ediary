package io.github.sipocheno.ediary

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import android.media.ExifInterface
import android.util.Base64
import com.googlecode.tesseract.android.TessBaseAPI
import java.io.ByteArrayInputStream
import java.io.File

/**
 * Fully offline on-device OCR helper backed by Tesseract4Android (Apache 2.0)
 * using RU/EN tessdata_fast models downloaded into <filesDir>/ocr-models/tessdata/.
 */
object AndroidOCR {
    private const val MAX_IMAGE_BYTES = 15 * 1024 * 1024
    private val tessLock = Any()

    private fun baseDir(context: Context): File = File(context.filesDir, "ocr-models")
    private fun tessDir(context: Context): File = File(baseDir(context), "tessdata")

    fun availableLanguages(context: Context): List<String> {
        val td = tessDir(context)
        val langs = mutableListOf<String>()
        val rus = File(td, "rus.traineddata")
        val eng = File(td, "eng.traineddata")
        if (rus.exists() && rus.length() > 1024) langs.add("rus")
        if (eng.exists() && eng.length() > 1024) langs.add("eng")
        return langs
    }

    fun isAvailable(context: Context): Boolean = availableLanguages(context).isNotEmpty()

    fun recognizeBase64(context: Context, imageB64: String): String {
        val langs = availableLanguages(context)
        if (langs.isEmpty()) {
            throw IllegalStateException("Языковые модели OCR не загружены (Настройки → Распознавание фото)")
        }
        val cleanB64 = imageB64.substringAfter("base64,", imageB64).trim()
        if (cleanB64.length > (MAX_IMAGE_BYTES * 4) / 3 + 1024) {
            throw IllegalArgumentException("Изображение слишком большое (максимум 15 МБ)")
        }
        val bytes = Base64.decode(cleanB64, Base64.DEFAULT)
        if (bytes.isEmpty() || bytes.size > MAX_IMAGE_BYTES) {
            throw IllegalArgumentException("Некорректный размер изображения")
        }
        val bmp = decodeAndOrient(bytes)
            ?: throw IllegalArgumentException("Не удалось декодировать изображение")

        return synchronized(tessLock) {
            val tess = TessBaseAPI()
            try {
                val langSpec = langs.joinToString("+")
                if (!tess.init(baseDir(context).absolutePath, langSpec)) {
                    throw IllegalStateException("Не удалось инициализировать Tesseract ($langSpec)")
                }
                tess.setImage(bmp)
                (tess.utF8Text ?: "").trim()
            } finally {
                tess.recycle()
                bmp.recycle()
            }
        }
    }

    private fun decodeAndOrient(bytes: ByteArray): Bitmap? {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
        var sample = 1
        while (maxOf(bounds.outWidth, bounds.outHeight) / sample > 2200) {
            sample *= 2
        }
        val opts = BitmapFactory.Options().apply { inSampleSize = sample }
        val raw = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts) ?: return null
        val orientation = try {
            ExifInterface(ByteArrayInputStream(bytes))
                .getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)
        } catch (_: Exception) {
            ExifInterface.ORIENTATION_NORMAL
        }
        val deg = when (orientation) {
            ExifInterface.ORIENTATION_ROTATE_90 -> 90f
            ExifInterface.ORIENTATION_ROTATE_180 -> 180f
            ExifInterface.ORIENTATION_ROTATE_270 -> 270f
            else -> 0f
        }
        if (deg == 0f) return raw
        val m = Matrix().apply { postRotate(deg) }
        val rotated = Bitmap.createBitmap(raw, 0, 0, raw.width, raw.height, m, true)
        if (rotated !== raw) raw.recycle()
        return rotated
    }
}
