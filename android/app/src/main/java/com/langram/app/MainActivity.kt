package com.langram.app

import android.os.Bundle
import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CardGiftcard
import androidx.compose.material.icons.filled.ChatBubble
import androidx.compose.material.icons.filled.Collections
import androidx.compose.material.icons.filled.Person
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging
import java.net.HttpURLConnection
import java.net.URL
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okhttp3.Response

// Android emulator -> host machine. For a physical device, replace with your server LAN/HTTPS URL.
private const val API_BASE = "http://10.0.2.2:8080"
private val Ink = Color(0xFF10111A)
private val Panel = Color(0xFF1A1C29)
private val Violet = Color(0xFF8B70FF)
private val Muted = Color(0xFF9A9CB0)

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent { LanGramApp() }
    }
}

private data class ApiResult(val status: Int, val body: JSONObject)
private suspend fun api(path: String, payload: JSONObject): ApiResult = withContext(Dispatchers.IO) {
    val conn = (URL("$API_BASE$path").openConnection() as HttpURLConnection)
    try {
        conn.requestMethod = "POST"
        conn.connectTimeout = 10000
        conn.readTimeout = 10000
        conn.setRequestProperty("Content-Type", "application/json")
        conn.doOutput = true
        conn.outputStream.use { it.write(payload.toString().toByteArray(Charsets.UTF_8)) }
        val status = conn.responseCode
        val stream = if (status in 200..299) conn.inputStream else conn.errorStream
        val text = stream?.bufferedReader()?.use { it.readText() } ?: "{}"
        ApiResult(status, JSONObject(text))
    } finally { conn.disconnect() }
}

@Composable
fun LanGramApp() {
    var authenticated by remember { mutableStateOf(false) }
    var token by remember { mutableStateOf("") }
    var userID by remember { mutableStateOf("") }
    var displayName by remember { mutableStateOf("") }
    var selected by remember { mutableIntStateOf(0) }
    var showChat by remember { mutableStateOf(false) }
    var activeChatId by remember { mutableStateOf("") }
    var activeChatTitle by remember { mutableStateOf("") }
    var activeChatGroup by remember { mutableStateOf(false) }
    var showChannel by remember { mutableStateOf(false) }
    var activeChannelId by remember { mutableStateOf("") }
    var activeChannelName by remember { mutableStateOf("") }
    var activeChannelRole by remember { mutableStateOf("") }
    val context = androidx.compose.ui.platform.LocalContext.current
    val scope = rememberCoroutineScope()
    val permissionLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }
    LaunchedEffect(authenticated, token) {
        if (authenticated && token.isNotBlank()) {
            if (Build.VERSION.SDK_INT >= 33 && ContextCompat.checkSelfPermission(context,Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED)
                permissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            try {
                if (FirebaseApp.getApps(context).isEmpty() && BuildConfig.FCM_APP_ID.isNotBlank() && BuildConfig.FCM_API_KEY.isNotBlank() && BuildConfig.FCM_PROJECT_ID.isNotBlank() && BuildConfig.FCM_SENDER_ID.isNotBlank()) {
                    val options=FirebaseOptions.Builder().setApplicationId(BuildConfig.FCM_APP_ID)
                        .setApiKey(BuildConfig.FCM_API_KEY).setProjectId(BuildConfig.FCM_PROJECT_ID)
                        .setGcmSenderId(BuildConfig.FCM_SENDER_ID).build()
                    FirebaseApp.initializeApp(context,options)
                }
                if (FirebaseApp.getApps(context).isNotEmpty()) FirebaseMessaging.getInstance().token.addOnSuccessListener { fcmToken ->
                    context.getSharedPreferences("langram_session",android.content.Context.MODE_PRIVATE).edit().putString("fcm_token",fcmToken).apply(); scope.launch { registerFcmToken(token,fcmToken) }
                }
            } catch(_:Exception) { }
        }
    }
    MaterialTheme(colorScheme = darkColorScheme(primary=Violet, background=Ink, surface=Panel,
        onBackground=Color.White, onSurface=Color.White)) {
        if (!authenticated) {
            AuthScreen(onSuccess = { t, id, name -> token=t; userID=id; displayName=name; context.getSharedPreferences("langram_session", android.content.Context.MODE_PRIVATE).edit().putString("token",t).apply(); authenticated=true })
        } else {
            Scaffold(containerColor=Ink, bottomBar={
                NavigationBar(containerColor=Panel) {
                    val labels=listOf("Чаты","Каналы","Подарки","NFT","Профиль")
                    val icons=listOf(Icons.Default.ChatBubble,Icons.Default.ChatBubble,Icons.Default.CardGiftcard,Icons.Default.Collections,Icons.Default.Person)
                    labels.forEachIndexed { i,label -> NavigationBarItem(selected=selected==i,onClick={selected=i},
                        icon={Icon(icons[i],contentDescription=label)},label={Text(label,fontSize=10.sp)}) }
                }
            }) { padding ->
                Column(Modifier.fillMaxSize().padding(padding).padding(horizontal=16.dp)) {
                    Spacer(Modifier.height(18.dp))
                    Text("LanGram",fontSize=28.sp,fontWeight=FontWeight.Bold)
                    Text("YOUR MESSAGES. YOUR COLLECTIONS.",fontSize=10.sp,color=Muted,letterSpacing=1.1.sp)
                    Spacer(Modifier.height(16.dp))
                    when(selected) {
                        0 -> ChatsHome(token, onOpen={ chatId, title, group -> activeChatId=chatId; activeChatTitle=title; activeChatGroup=group; showChat=true })
                        1 -> ChannelsHome(token, onOpen={ id,name,role -> activeChannelId=id; activeChannelName=name; activeChannelRole=role; showChannel=true })
                        2 -> InfoScreen("Цифровые подарки","Каталог пока демонстрационный. Выпуск предметов ещё не подключён.")
                        3 -> NFTCollectionScreen(token)
                        else -> Column {
                            InfoScreen("Профиль","$displayName\n$userID\n\nСессия активна в текущем запуске.")
                            Spacer(Modifier.height(16.dp))
                            Button(onClick={
                                val prefs=context.getSharedPreferences("langram_session", android.content.Context.MODE_PRIVATE)
                                val fcm=prefs.getString("fcm_token","") ?: ""
                                scope.launch { if(fcm.isNotBlank()) unregisterFcmToken(token,fcm) }
                                authenticated=false;token="";userID="";displayName="";prefs.edit().clear().apply()
                            }) { Text("Выйти") }
                        }
                    }
                }
            }
            if(showChat) ChatDetailScreen(token,activeChatId,activeChatTitle,activeChatGroup,userID,onBack={showChat=false})
            if(showChannel) ChannelDetailScreen(token,activeChannelId,activeChannelName,activeChannelRole,onBack={showChannel=false})

        }
    }
}

@Composable
private fun AuthScreen(onSuccess:(String,String,String)->Unit) {
    var mode by remember { mutableStateOf("login") }
    var virtualID by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    var stage by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("Войдите или создайте аккаунт через Telegram-бота LanGram.") }
    val scope= rememberCoroutineScope()
    Column(Modifier.fillMaxSize().background(Ink).padding(24.dp),verticalArrangement=Arrangement.Center) {
        Text("LanGram",fontSize=34.sp,fontWeight=FontWeight.Bold,color=Color.White)
        Text("YOUR MESSAGES. YOUR COLLECTIONS.",fontSize=10.sp,color=Muted)
        Spacer(Modifier.height(28.dp))
        Text(if(mode=="login") "Вход" else if(stage) "Подтверждение" else "Регистрация",
            fontSize=24.sp,fontWeight=FontWeight.SemiBold)
        Spacer(Modifier.height(12.dp))
        if(!stage) {
            OutlinedTextField(virtualID,{virtualID=it.uppercase()},label={Text("LanGram ID")},modifier=Modifier.fillMaxWidth(),
                singleLine=true)
            if(mode=="register") OutlinedTextField(name,{name=it},label={Text("Имя в профиле")},modifier=Modifier.fillMaxWidth(),singleLine=true)
            OutlinedTextField(password,{password=it},label={Text("Пароль (10–72 символа)")},modifier=Modifier.fillMaxWidth(),
                singleLine=true)
        } else {
            Text("Код подтверждения пришёл в Telegram-бот LanGram.",color=Muted)
            OutlinedTextField(code,{code=it.filter(Char::isDigit).take(6)},label={Text("6-значный код")},
                modifier=Modifier.fillMaxWidth(),singleLine=true)
        }
        Spacer(Modifier.height(14.dp))
        Text(message,color=Muted,fontSize=13.sp)
        Spacer(Modifier.height(14.dp))
        Button(enabled=!busy,onClick={
            busy=true; message="Обрабатываем запрос…"
            scope.launch {
                try {
                    val result= if(mode=="login") api("/v1/auth/login",JSONObject().put("virtual_id",virtualID.trim()).put("password",password))
                    else if(!stage) api("/v1/auth/begin",JSONObject().put("virtual_id",virtualID.trim()).put("display_name",name.trim()).put("password",password))
                    else api("/v1/auth/confirm",JSONObject().put("virtual_id",virtualID.trim()).put("code",code))
                    if(result.status in 200..299) {
                        if(mode=="register" && !stage) { stage=true; message=result.body.optString("message","Код отправлен в Telegram.") }
                        else {
                            val user=result.body.optJSONObject("user") ?: JSONObject()
                            onSuccess(result.body.optString("token"),user.optString("virtual_id",virtualID),user.optString("display_name",name))
                        }
                    } else message=result.body.optString("message","Ошибка API (${result.status})")
                } catch(e:Exception) { message="Не удалось связаться с сервером. Проверь API_BASE и запущенный backend." }
                busy=false
            }
        },modifier=Modifier.fillMaxWidth()) {
            Text(if(busy) "Подождите…" else if(stage) "Подтвердить код" else if(mode=="login") "Войти" else "Отправить код")
        }
        TextButton(onClick={mode=if(mode=="login") "register" else "login";stage=false;message="Используйте LanGram ID, полученный в Telegram-боте."}) {
            Text(if(mode=="login") "Создать аккаунт" else "Уже есть аккаунт? Войти")
        }
        if(stage) TextButton(onClick={stage=false;code=""}) { Text("Назад") }
    }
}

@Composable
private fun InfoScreen(title:String,description:String) {
    Text(title,fontSize=22.sp,fontWeight=FontWeight.SemiBold)
    Spacer(Modifier.height(12.dp))
    Box(Modifier.fillMaxWidth().background(Panel,RoundedCornerShape(18.dp)).padding(18.dp)) {
        Text(description,color=Muted,fontSize=13.sp)
    }
}


private suspend fun unregisterFcmToken(bearer:String,fcmToken:String) = withContext(Dispatchers.IO) {
    try {
        val conn=(URL("$API_BASE/v1/devices/fcm").openConnection() as HttpURLConnection)
        try {
            conn.requestMethod="DELETE"; conn.connectTimeout=10000; conn.readTimeout=10000
            conn.setRequestProperty("Authorization","Bearer $bearer"); conn.setRequestProperty("Content-Type","application/json")
            conn.doOutput=true; conn.outputStream.use{it.write(JSONObject().put("token",fcmToken).toString().toByteArray())}
            conn.responseCode
        } finally { conn.disconnect() }
    } catch(_:Exception) {}
}

private suspend fun registerFcmToken(bearer:String, fcmToken:String) = withContext(Dispatchers.IO) {
    try {
        val conn=(URL("$API_BASE/v1/devices/fcm").openConnection() as HttpURLConnection)
        try {
            conn.requestMethod="PUT"; conn.connectTimeout=10000; conn.readTimeout=10000
            conn.setRequestProperty("Authorization","Bearer $bearer"); conn.setRequestProperty("Content-Type","application/json")
            conn.doOutput=true; conn.outputStream.use{it.write(JSONObject().put("token",fcmToken).put("platform","android").toString().toByteArray())}
            conn.responseCode
        } finally { conn.disconnect() }
    } catch(_:Exception) {}
}


private suspend fun authorizedPatch(path:String,token:String,payload:JSONObject):JSONObject=withContext(Dispatchers.IO){
 val conn=(URL("$API_BASE$path").openConnection() as HttpURLConnection)
 try{conn.requestMethod="PATCH";conn.connectTimeout=10000;conn.readTimeout=10000;conn.setRequestProperty("Authorization","Bearer $token");conn.setRequestProperty("Content-Type","application/json");conn.doOutput=true;conn.outputStream.use{it.write(payload.toString().toByteArray())}
 val status=conn.responseCode;val stream=if(status in 200..299)conn.inputStream else conn.errorStream;val text=stream?.bufferedReader()?.use{it.readText()}?:"{}";if(status !in 200..299)throw IllegalStateException("API $status: $text");JSONObject(text)
 }finally{conn.disconnect()}
}

private suspend fun authorizedDelete(path:String,token:String):JSONObject=withContext(Dispatchers.IO){
 val conn=(URL("$API_BASE$path").openConnection() as HttpURLConnection)
 try{conn.requestMethod="DELETE";conn.connectTimeout=10000;conn.readTimeout=10000;conn.setRequestProperty("Authorization","Bearer $token")
 val status=conn.responseCode;val stream=if(status in 200..299)conn.inputStream else conn.errorStream;val text=stream?.bufferedReader()?.use{it.readText()}?:"{}"
 if(status !in 200..299)throw IllegalStateException("API $status: $text");JSONObject(text)
 }finally{conn.disconnect()}
}

private data class ChannelItem(val id:String,val name:String,val description:String,val owner:String,val subscribers:Int,val subscribed:Boolean,val role:String)
private data class ChannelPost(val id:String,val author:String,val body:String,val created:String)

@Composable
private fun ChannelsHome(token:String,onOpen:(String,String,String)->Unit) {
 val scope=rememberCoroutineScope()
 var channels by remember{mutableStateOf(listOf<ChannelItem>())}
 var error by remember{mutableStateOf("")}
 var create by remember{mutableStateOf(false)}
 var name by remember{mutableStateOf("")}
 var description by remember{mutableStateOf("")}
 var busy by remember{mutableStateOf(false)}
 fun refresh(){scope.launch{try{
   val j=authorizedGet("/v1/channels",token);val a=j.optJSONArray("channels")
   channels=(0 until (a?.length()?:0)).mapNotNull{i->a?.optJSONObject(i)?.let{c->ChannelItem(c.optString("id"),c.optString("name"),c.optString("description"),c.optString("owner_name"),c.optInt("subscribers"),c.optBoolean("is_subscribed"),c.optString("role"))}}
   error=""
 }catch(e:Exception){error=e.message?:"Не удалось загрузить каналы"}}}
 LaunchedEffect(token){refresh()}
 Column(Modifier.fillMaxSize()){
  Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.SpaceBetween){
   Text("Каналы",fontSize=22.sp,fontWeight=FontWeight.SemiBold)
   Button(onClick={create=true}){Text("＋ Создать")}
  }
  Text("Публичные ленты и авторские публикации",color=Muted,fontSize=12.sp)
  if(error.isNotBlank())Text(error,color=Color(0xFFFF7777),fontSize=12.sp)
  if(channels.isEmpty())Box(Modifier.fillMaxWidth().weight(1f),contentAlignment=Alignment.Center){Text("Каналов пока нет — создайте первый.",color=Muted)}
  else LazyColumn(Modifier.weight(1f),verticalArrangement=Arrangement.spacedBy(8.dp)){
   items(channels,key={it.id}){c->
    Column(Modifier.fillMaxWidth().background(Panel,RoundedCornerShape(16.dp)).padding(14.dp)){
     Text(c.name,fontWeight=FontWeight.Bold,fontSize=17.sp)
     if(c.description.isNotBlank())Text(c.description,color=Muted,fontSize=12.sp)
     Text("${c.subscribers} подписчиков · ${c.owner}",color=Muted,fontSize=11.sp)
     Spacer(Modifier.height(8.dp))
     Row(horizontalArrangement=Arrangement.spacedBy(8.dp)){
      if(c.subscribed)Button(onClick={onOpen(c.id,c.name,c.role)}){Text("Открыть")}
      else Button(enabled=!busy,onClick={busy=true;scope.launch{try{authorizedPost("/v1/channels/${c.id}/subscribe",token,JSONObject());onOpen(c.id,c.name,"subscriber");refresh()}catch(e:Exception){error=e.message?:"Ошибка подписки"}finally{busy=false}}}){Text("Подписаться")}
     }
    }
   }
  }
 }
 if(create)AlertDialog(onDismissRequest={create=false},title={Text("Новый канал")},text={Column{
  OutlinedTextField(name,{name=it},label={Text("Название")},singleLine=true)
  OutlinedTextField(description,{description=it},label={Text("Описание")},maxLines=3)
 }},confirmButton={TextButton(enabled=!busy&&name.trim().length>=2,onClick={busy=true;scope.launch{try{
  val j=authorizedPost("/v1/channels",token,JSONObject().put("name",name.trim()).put("description",description.trim()))
  create=false;onOpen(j.optString("id"),j.optString("name"),"owner");refresh()
 }catch(e:Exception){error=e.message?:"Не удалось создать канал"}finally{busy=false}}}){Text("Создать")}},
 dismissButton={TextButton(onClick={create=false}){Text("Отмена")}})
}

@Composable
private fun ChannelDetailScreen(token:String,channelId:String,name:String,role:String,onBack:()->Unit){
 val scope=rememberCoroutineScope();var posts by remember{mutableStateOf(listOf<ChannelPost>())};var draft by remember{mutableStateOf("")};var error by remember{mutableStateOf("")}
 fun refresh(){scope.launch{try{val j=authorizedGet("/v1/channels/$channelId/posts",token);val a=j.optJSONArray("posts");posts=(0 until(a?.length()?:0)).mapNotNull{i->a?.optJSONObject(i)?.let{ChannelPost(it.optString("id"),it.optString("author_name"),it.optString("body"),it.optString("created_at"))}}.reversed();error=""}catch(e:Exception){error=e.message?:"Не удалось загрузить публикации"}}}
 LaunchedEffect(channelId){refresh()}
 Column(Modifier.fillMaxSize()){
  Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically){TextButton(onClick=onBack){Text("‹ Назад")};Text(name,fontWeight=FontWeight.Bold,fontSize=18.sp)}
  Text(if(role=="owner"||role=="admin")"Вы администратор канала" else "Подписка активна",color=Muted,fontSize=12.sp)
  if(error.isNotBlank())Text(error,color=Color(0xFFFF7777),fontSize=12.sp)
  if(posts.isEmpty())Box(Modifier.weight(1f).fillMaxWidth(),contentAlignment=Alignment.Center){Text("Публикаций пока нет",color=Muted)}
  else LazyColumn(Modifier.weight(1f).fillMaxWidth(),verticalArrangement=Arrangement.spacedBy(8.dp)){items(posts,key={it.id}){p->Column(Modifier.fillMaxWidth().background(Panel,RoundedCornerShape(14.dp)).padding(14.dp)){Text(p.author,color=Violet,fontSize=12.sp);Text(p.body);Text(p.created.take(16).replace("T"," "),color=Muted,fontSize=10.sp)}}}
  if(role=="owner"||role=="admin")Row(Modifier.fillMaxWidth().padding(vertical=8.dp),verticalAlignment=Alignment.CenterVertically){
   OutlinedTextField(draft,{draft=it},modifier=Modifier.weight(1f),placeholder={Text("Новая публикация…")},maxLines=4)
   Spacer(Modifier.width(8.dp));Button(enabled=draft.isNotBlank(),onClick={val body=draft.trim();draft="";scope.launch{try{authorizedPost("/v1/channels/$channelId/posts",token,JSONObject().put("body",body));refresh()}catch(e:Exception){error=e.message?:"Публикация не отправлена";draft=body}}}){Text("Опубликовать")}
  }
 }
}

private val httpClient = OkHttpClient()

private suspend fun authorizedGet(path:String, token:String): JSONObject = withContext(Dispatchers.IO) {
    val conn=(URL("$API_BASE$path").openConnection() as HttpURLConnection)
    try {
        conn.requestMethod="GET"
        conn.connectTimeout=10000; conn.readTimeout=10000
        conn.setRequestProperty("Authorization","Bearer $token")
        val status=conn.responseCode
        val stream=if(status in 200..299) conn.inputStream else conn.errorStream
        val text=stream?.bufferedReader()?.use{it.readText()} ?: "{}"
        if(status !in 200..299) throw IllegalStateException("API $status: $text")
        JSONObject(text)
    } finally { conn.disconnect() }
}
private suspend fun authorizedPost(path:String,token:String,payload:JSONObject): JSONObject = withContext(Dispatchers.IO) {
    val conn=(URL("$API_BASE$path").openConnection() as HttpURLConnection)
    try {
        conn.requestMethod="POST"; conn.connectTimeout=10000; conn.readTimeout=10000
        conn.setRequestProperty("Authorization","Bearer $token")
        conn.setRequestProperty("Content-Type","application/json")
        conn.doOutput=true; conn.outputStream.use{it.write(payload.toString().toByteArray(Charsets.UTF_8))}
        val status=conn.responseCode; val stream=if(status in 200..299) conn.inputStream else conn.errorStream
        val text=stream?.bufferedReader()?.use{it.readText()} ?: "{}"
        if(status !in 200..299) throw IllegalStateException("API $status: $text")
        JSONObject(text)
    } finally { conn.disconnect() }
}
private data class ChatItem(val id:String,val title:String,val group:Boolean,val unread:Int)
private data class MessageItem(val id:String,val senderId:String,val sender:String,val body:String,val created:String,val deleted:Boolean=false,val edited:Boolean=false,val reactions:Map<String,Int> = emptyMap())

@Composable
private fun ChatsHome(token:String,onOpen:(String,String,Boolean)->Unit) {
 val scope=rememberCoroutineScope()
 var chats by remember{mutableStateOf(listOf<ChatItem>())};var error by remember{mutableStateOf("")}
 var showCreate by remember{mutableStateOf(false)};var memberIDs by remember{mutableStateOf("")};var groupTitle by remember{mutableStateOf("")};var busy by remember{mutableStateOf(false)}
 fun refresh(){scope.launch{try{val j=authorizedGet("/v1/chats",token);val a=j.optJSONArray("chats");chats=(0 until(a?.length()?:0)).mapNotNull{i->a?.optJSONObject(i)?.let{ChatItem(it.optString("id"),it.optString("title").ifBlank{"Чат"},it.optBoolean("is_group"),it.optInt("unread_count"))}};error=""}catch(e:Exception){error=e.message?:"Не удалось загрузить чаты"}}}
 LaunchedEffect(token){while(true){refresh();kotlinx.coroutines.delay(20000)}}
 Column(Modifier.fillMaxSize()){
  Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.SpaceBetween){Text("Ваши чаты",fontSize=22.sp,fontWeight=FontWeight.SemiBold);Button(onClick={showCreate=true}){Text("＋ Новый")}}
  if(error.isNotBlank())Text(error,color=Color(0xFFFF7777),fontSize=12.sp)
  if(chats.isEmpty())Box(Modifier.fillMaxWidth().weight(1f),contentAlignment=Alignment.Center){Text("Пока нет диалогов. Создайте чат по LanGram ID.",color=Muted)}
  else LazyColumn(Modifier.weight(1f),verticalArrangement=Arrangement.spacedBy(8.dp)){items(chats,key={it.id}){c->
   Row(Modifier.fillMaxWidth().background(Panel,RoundedCornerShape(16.dp)).clickable{onOpen(c.id,c.title,c.group)}.padding(16.dp),verticalAlignment=Alignment.CenterVertically){
    Text(if(c.group)"👥" else "✉",fontSize=20.sp);Spacer(Modifier.width(12.dp));Column(Modifier.weight(1f)){Text(c.title,fontWeight=FontWeight.SemiBold);Text(if(c.group)"Групповой чат" else "Личный диалог",color=Muted,fontSize=12.sp)}
    if(c.unread>0)Box(Modifier.background(Violet,RoundedCornerShape(50)).padding(horizontal=9.dp,vertical=5.dp)){Text(c.unread.toString(),fontSize=12.sp,color=Color.White)}
   }
  }}
 }
 if(showCreate)AlertDialog(onDismissRequest={showCreate=false},title={Text("Новый чат / группа")},text={Column{
  Text("LanGram ID участников, через запятую (до 49)",fontSize=12.sp,color=Muted)
  OutlinedTextField(memberIDs,{memberIDs=it.uppercase()},label={Text("LG-RU-0000-0000, …")},singleLine=false)
  OutlinedTextField(groupTitle,{groupTitle=it},label={Text("Название группы (необязательно)")},singleLine=true)
 }},confirmButton={TextButton(enabled=!busy&&memberIDs.isNotBlank(),onClick={busy=true;scope.launch{try{
  val ids=memberIDs.split(",").map{it.trim()}.filter{it.isNotBlank()}.distinct()
  val payload=JSONObject().put("member_virtual_ids",org.json.JSONArray(ids)).put("title",groupTitle.trim())
  val res=authorizedPost("/v1/chats",token,payload);val id=res.optString("chat_id");val title=res.optString("title").ifBlank{groupTitle.ifBlank{ids.first()}}
  showCreate=false;onOpen(id,title,groupTitle.isNotBlank()||ids.size>1);refresh()
 }catch(e:Exception){error=e.message?:"Ошибка создания чата"}finally{busy=false}}}){Text(if(busy)"Создаём…" else "Создать")}},dismissButton={TextButton(onClick={showCreate=false}){Text("Отмена")}})
}

@Composable
private fun ChatDetailScreen(token:String,chatId:String,title:String,isGroup:Boolean,currentUserID:String,onBack:()->Unit) {
    val scope= rememberCoroutineScope()
    var messages by remember { mutableStateOf(listOf<MessageItem>()) }
    var draft by remember { mutableStateOf("") }
    var status by remember { mutableStateOf("Подключаем realtime…") }
    var typing by remember { mutableStateOf(false) }
    var ws by remember { mutableStateOf<WebSocket?>(null) }
    var manageMembers by remember{mutableStateOf(false)}
    var memberVirtualID by remember{mutableStateOf("")}
    var memberError by remember{mutableStateOf("")}
    var editTarget by remember{mutableStateOf<MessageItem?>(null)}
    var editBody by remember{mutableStateOf("")}
    var editError by remember{mutableStateOf("")}
    fun addMessage(m:MessageItem) { if(messages.none{it.id==m.id}) messages=(messages+m).takeLast(300) }
    fun parseMessage(j:JSONObject):MessageItem {
        val reactionObj=j.optJSONObject("reactions");val reactionMap=mutableMapOf<String,Int>()
        reactionObj?.keys()?.forEach{key->reactionMap[key]=reactionObj.optInt(key)}
        return MessageItem(j.optString("id"),j.optString("sender_id"),j.optString("sender_name","Собеседник"),j.optString("body"),j.optString("created_at"),j.optBoolean("deleted"),j.has("edited_at")&&!j.isNull("edited_at"),reactionMap)
    }
    LaunchedEffect(chatId,token) {
        try {
            val result=authorizedGet("/v1/chats/$chatId/messages",token)
            val arr=result.optJSONArray("messages")
            messages=(0 until (arr?.length() ?: 0)).mapNotNull{ i->arr?.optJSONObject(i)?.let{parseMessage(it)} }.reversed()
        } catch(e:Exception){status="История не загружена: ${e.message}"}
        val wsUrl=API_BASE.replace("http://","ws://").replace("https://","wss://")+"/v1/ws?chat_id=$chatId"
        val req=Request.Builder().url(wsUrl).header("Authorization","Bearer $token").build()
        ws=httpClient.newWebSocket(req,object:WebSocketListener(){
            override fun onOpen(webSocket:WebSocket,response:Response){status="В сети"}
            override fun onMessage(webSocket:WebSocket,text:String){
                try { val event=JSONObject(text); when(event.optString("type")){
                    "message" -> event.optJSONObject("message")?.let{ val m=parseMessage(it); scope.launch{addMessage(m); try{authorizedPost("/v1/chats/$chatId/read",token,JSONObject())}catch(_:Exception){}} }
                    "typing" -> { val active=event.optBoolean("typing"); scope.launch{typing=active} }
                    "reaction" -> { val mid=event.optString("message_id");val emoji=event.optString("emoji");val count=event.optInt("count");scope.launch{messages=messages.map{m->if(m.id==mid){val r=m.reactions.toMutableMap();if(count<=0)r.remove(emoji)else r[emoji]=count;m.copy(reactions=r)}else m}} }
                    "presence" -> { if(event.optBoolean("online")) scope.launch{status="Собеседник онлайн"} }
                }} catch(_:Exception){}
            }
            override fun onFailure(webSocket:WebSocket,t:Throwable,response:Response?){status="Realtime недоступен; обновите экран позже"}
            override fun onClosed(webSocket:WebSocket,code:Int,reason:String){status="Соединение закрыто"}
        })
    }
    DisposableEffect(chatId) { onDispose { ws?.close(1000,"screen closed") } }
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically) {
            TextButton(onClick=onBack){Text("‹ Назад")}
            Column(Modifier.weight(1f)){Text(title,fontWeight=FontWeight.SemiBold,fontSize=18.sp);Text(status,color=Muted,fontSize=11.sp)}
            if(isGroup) TextButton(onClick={manageMembers=true}){Text("Участники")}
        }
        if(typing) Text("Собеседник печатает…",color=Muted,fontSize=12.sp)
        LazyColumn(Modifier.weight(1f).fillMaxWidth(),reverseLayout=false,verticalArrangement=Arrangement.spacedBy(8.dp)) {
            items(messages,key={it.id}) { m ->
                Column(Modifier.fillMaxWidth().background(Panel,RoundedCornerShape(14.dp)).padding(12.dp)) {
                    Text(m.sender,fontSize=11.sp,color=Violet,fontWeight=FontWeight.Medium)
                    Text(m.body)
                    Row(horizontalArrangement=Arrangement.spacedBy(2.dp)) {
                        listOf("👍","❤️","😂","🔥","👏").forEach { emoji ->
                            TextButton(onClick={scope.launch{try{val ev=authorizedPost("/v1/chats/$chatId/messages/${m.id}/reactions",token,JSONObject().put("emoji",emoji));val count=ev.optInt("count");messages=messages.map{item->if(item.id==m.id){val rr=item.reactions.toMutableMap();if(count<=0)rr.remove(emoji)else rr[emoji]=count;item.copy(reactions=rr)}else item}}catch(e:Exception){status="Реакция не отправлена"}}}) {
                                Text(if((m.reactions[emoji]?:0)>0)"$emoji ${m.reactions[emoji]}" else emoji,fontSize=11.sp)
                            }
                        }
                    }
                    if(m.senderId==currentUserID&&!m.deleted)Row(horizontalArrangement=Arrangement.spacedBy(4.dp)){
                        TextButton(onClick={editTarget=m;editBody=m.body;editError=""}){Text("Изменить",fontSize=10.sp)}
                        TextButton(onClick={scope.launch{try{authorizedDelete("/v1/chats/$chatId/messages/${m.id}",token);messages=messages.map{if(it.id==m.id)it.copy(body="Сообщение удалено",deleted=true)else it}}catch(e:Exception){status="Не удалось удалить: ${e.message}"}}}){Text("Удалить",fontSize=10.sp)}
                    }
                    Text(m.created.take(16).replace("T"," ")+(if(m.edited)" · изменено" else ""),fontSize=9.sp,color=Muted)
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(vertical=8.dp),verticalAlignment=Alignment.CenterVertically) {
            OutlinedTextField(draft,{draft=it;ws?.send(JSONObject().put("type","typing").put("typing",it.isNotBlank()).toString())},
                modifier=Modifier.weight(1f),placeholder={Text("Сообщение…")},maxLines=4)
            Spacer(Modifier.width(8.dp))
            Button(enabled=draft.isNotBlank(),onClick={val text=draft.trim();draft="";ws?.send(JSONObject().put("type","typing").put("typing",false).toString());scope.launch{
                try { val res=authorizedPost("/v1/chats/$chatId/messages",token,JSONObject().put("body",text)); addMessage(parseMessage(res)) }
                catch(e:Exception){status="Не отправлено: ${e.message}";draft=text}
            }}){Text("➤")}
        }
    }
    if(editTarget!=null) AlertDialog(onDismissRequest={editTarget=null},title={Text("Редактировать сообщение")},
      text={Column{OutlinedTextField(editBody,{editBody=it},maxLines=5);if(editError.isNotBlank())Text(editError,color=Color(0xFFFF7777))}},
      confirmButton={TextButton(enabled=editBody.trim().isNotBlank(),onClick={val target=editTarget!!;scope.launch{try{val updated=authorizedPatch("/v1/chats/$chatId/messages/${target.id}",token,JSONObject().put("body",editBody.trim()));val item=parseMessage(updated);messages=messages.map{if(it.id==target.id)item else it};editTarget=null}catch(e:Exception){editError=e.message?:"Не удалось сохранить"}}}){Text("Сохранить")}},
      dismissButton={TextButton(onClick={editTarget=null}){Text("Отмена")}})
    if(manageMembers) AlertDialog(onDismissRequest={manageMembers=false},title={Text("Управление участниками")},
      text={Column{
       Text("Введите LanGram ID. Действия доступны создателю группового чата.",fontSize=12.sp,color=Muted)
       OutlinedTextField(memberVirtualID,{memberVirtualID=it.uppercase()},label={Text("LanGram ID")},singleLine=true)
       if(memberError.isNotBlank())Text(memberError,color=Color(0xFFFF7777),fontSize=12.sp)
      }},
      confirmButton={Column(horizontalAlignment=Alignment.End){
       TextButton(onClick={scope.launch{try{authorizedPost("/v1/chats/$chatId/members",token,JSONObject().put("virtual_id",memberVirtualID.trim()));memberError="Участник добавлен";memberVirtualID=""}catch(e:Exception){memberError=e.message?:"Не удалось добавить"}}}){Text("Добавить")}
       TextButton(onClick={scope.launch{try{authorizedDelete("/v1/chats/$chatId/members/${memberVirtualID.trim()}",token);memberError="Участник удалён";memberVirtualID=""}catch(e:Exception){memberError=e.message?:"Не удалось удалить"}}}){Text("Удалить по ID")}
      }},
      dismissButton={TextButton(onClick={manageMembers=false}){Text("Закрыть")}})

}



@Composable
private fun NFTCollectionScreen(token:String) {
 val scope=rememberCoroutineScope()
 var items by remember { mutableStateOf(listOf<JSONObject>()) }
 var name by remember { mutableStateOf("") }; var image by remember { mutableStateOf("") }
 var description by remember { mutableStateOf("") }; var chain by remember { mutableStateOf("polygon") }
 var status by remember { mutableStateOf("") }; var busy by remember { mutableStateOf(false) }
 fun refresh(){ scope.launch { try { val j=authorizedGet("/v1/nfts",token); val a=j.optJSONArray("items"); items=(0 until (a?.length()?:0)).mapNotNull{a?.optJSONObject(it)}; status="" } catch(e:Exception){status=e.message?:"Не удалось загрузить NFT"} } }
 LaunchedEffect(token){refresh()}
 Text("NFT COLLECTION",fontSize=22.sp,fontWeight=FontWeight.Bold)
 Text("Создавайте карточки NFT и готовьте метаданные к выпуску",color=Muted,fontSize=12.sp)
 Spacer(Modifier.height(10.dp))
 OutlinedTextField(name,{name=it},label={Text("Название NFT")},modifier=Modifier.fillMaxWidth())
 OutlinedTextField(description,{description=it},label={Text("Описание (необязательно)")},modifier=Modifier.fillMaxWidth())
 OutlinedTextField(image,{image=it},label={Text("Image URL (HTTPS или IPFS)")},modifier=Modifier.fillMaxWidth())
 OutlinedTextField(chain,{chain=it},label={Text("Сеть: polygon / ethereum / base…")},modifier=Modifier.fillMaxWidth())
 Button(enabled=!busy&&name.isNotBlank()&&image.isNotBlank(),onClick={busy=true;scope.launch{try{authorizedPost("/v1/nfts",token,JSONObject().put("name",name).put("description",description).put("image_url",image).put("chain",chain));name="";description="";image="";refresh();status="NFT draft создан. Для реального mint нужен wallet и chain signer."}catch(e:Exception){status=e.message?:"Ошибка создания"};busy=false}}){Text(if(busy)"Создание…" else "Создать NFT draft")}
 if(status.isNotBlank()) Text(status,color=Muted,fontSize=12.sp)
 Spacer(Modifier.height(12.dp)); Text("МОЯ КОЛЛЕКЦИЯ · ${items.size}",fontWeight=FontWeight.SemiBold)
 LazyColumn(Modifier.fillMaxWidth().heightIn(max=320.dp),verticalArrangement=Arrangement.spacedBy(8.dp)) {
  items(items){ n -> Card(colors=CardDefaults.cardColors(containerColor=Panel),modifier=Modifier.fillMaxWidth()){Column(Modifier.padding(14.dp)){Text(n.optString("name"),fontWeight=FontWeight.Bold);Text(n.optString("description"),color=Muted);Text("${n.optString("chain").uppercase()} · ${n.optString("status").uppercase()}",color=Violet,fontSize=11.sp);if(n.optString("image_url").isNotBlank()) Text(n.optString("image_url"),color=Muted,fontSize=10.sp)}} }
 }
 Text("Важно: пока создаётся off-chain draft. Статус minted будет выставляться только после интеграции и проверки транзакции в сети.",color=Muted,fontSize=11.sp)
}
