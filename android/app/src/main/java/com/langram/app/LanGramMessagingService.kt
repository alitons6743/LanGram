package com.langram.app

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.core.app.NotificationCompat
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONObject

class LanGramMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        val prefs=getSharedPreferences("langram_session",Context.MODE_PRIVATE)
        prefs.edit().putString("fcm_token",token).apply()
        val bearer=prefs.getString("token","") ?: ""
        if(bearer.isNotBlank()) Thread { register(token,bearer) }.start()
    }
    override fun onMessageReceived(message: RemoteMessage) {
        val title=message.notification?.title ?: message.data["title"] ?: "LanGram"
        val body=message.notification?.body ?: message.data["body"] ?: "Новое сообщение"
        showNotification(title,body,message.data["chat_id"])
    }
    private fun register(token:String,bearer:String) {
        try {
            val conn=(URL("http://10.0.2.2:8080/v1/devices/fcm").openConnection() as HttpURLConnection)
            conn.requestMethod="PUT"; conn.connectTimeout=10000; conn.readTimeout=10000
            conn.setRequestProperty("Authorization","Bearer $bearer")
            conn.setRequestProperty("Content-Type","application/json"); conn.doOutput=true
            conn.outputStream.use{it.write(JSONObject().put("token",token).put("platform","android").toString().toByteArray())}
            conn.responseCode; conn.disconnect()
        } catch(_:Exception) {}
    }
    private fun showNotification(title:String,body:String,chatId:String?) {
        val manager=getSystemService(NotificationManager::class.java)
        if(Build.VERSION.SDK_INT>=26) manager.createNotificationChannel(NotificationChannel("langram_messages","Сообщения LanGram",NotificationManager.IMPORTANCE_HIGH))
        val intent=Intent(this,MainActivity::class.java).apply { flags=Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP; putExtra("chat_id",chatId).putExtra("channel_id",message.data["channel_id"]) }
        val pending=PendingIntent.getActivity(this,chatId?.hashCode() ?: 0,intent,PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        val notification=NotificationCompat.Builder(this,"langram_messages")
            .setSmallIcon(android.R.drawable.sym_action_chat).setContentTitle(title).setContentText(body)
            .setAutoCancel(true).setContentIntent(pending).setPriority(NotificationCompat.PRIORITY_HIGH).build()
        manager.notify(chatId?.hashCode() ?: System.currentTimeMillis().toInt(),notification)
    }
}
