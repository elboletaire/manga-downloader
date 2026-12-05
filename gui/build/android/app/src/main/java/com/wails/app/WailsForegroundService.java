package com.wails.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;
import android.util.Log;

import androidx.annotation.Nullable;
import androidx.core.app.NotificationCompat;

/**
 * A minimal started foreground service. It does no work of its own — its purpose
 * is to keep the app's process alive (with the required ongoing notification) so
 * the developer's Go goroutines keep running while the app is backgrounded,
 * which Android would otherwise be free to kill. Start it from
 * {@link WailsBridge#startForegroundService(String)} and stop it with
 * {@link WailsBridge#stopForegroundService()}.
 */
public class WailsForegroundService extends android.app.Service {
    public static final String ACTION_START = "com.wails.app.FGS_START";
    /** Sent with startService, so a stop that overtakes the start still meets its startForeground */
    public static final String ACTION_STOP = "com.wails.app.FGS_STOP";
    private static final String TAG = "WailsForegroundService";
    private static final String CHANNEL_ID = "wails_foreground";
    static final int NOTIFICATION_ID = 0x57A1; // "WAI"
    /** Whether the service is up, so an update never posts a notification that outlives it */
    static volatile boolean running;
    // an update that came between the start and this onStartCommand, used by the start
    static volatile String pendingTitle, pendingText;

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String title = "Wails";
        String text = "Running in the background";
        if (intent != null) {
            if (intent.getStringExtra("title") != null) title = intent.getStringExtra("title");
            if (intent.getStringExtra("text") != null) text = intent.getStringExtra("text");
        }
        boolean stop = intent != null && ACTION_STOP.equals(intent.getAction());
        if (!stop && pendingText != null) {
            title = pendingTitle;
            text = pendingText;
        }
        pendingTitle = null;
        pendingText = null;

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationChannel ch = new NotificationChannel(
                    CHANNEL_ID, "Background work", NotificationManager.IMPORTANCE_LOW);
            ((NotificationManager) getSystemService(NOTIFICATION_SERVICE)).createNotificationChannel(ch);
        }

        // a stop makes the startForeground too: the start that came before it still owes one
        Notification n = buildNotification(this, title, text);
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                startForeground(NOTIFICATION_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
            } else {
                startForeground(NOTIFICATION_ID, n);
            }
        } catch (RuntimeException e) {
            // a start the system refuses, such as one after the dataSync time limit
            Log.e(TAG, "startForeground refused", e);
            running = false;
            stopSelf();
            return START_NOT_STICKY;
        }
        running = !stop;
        if (stop) {
            stopForeground(STOP_FOREGROUND_REMOVE);
            // only the latest start may stop it, so a start queued behind this stop survives
            stopSelf(startId);
        }
        // Not restarted if the OS kills the process: the download went with it, and
        // a restart would leave a "running" notification with nothing behind it.
        return START_NOT_STICKY;
    }

    // Android 15 stops a dataSync service after six hours in a day, calling this
    // first: stop it. The Go side isn't told, so its keep-alive ends with the run.
    @Override
    public void onTimeout(int startId, int fgsType) {
        stopSelf();
    }

    @Override
    public void onDestroy() {
        running = false;
        super.onDestroy();
    }

    /** The ongoing notification, built the same way for the service and for its updates. */
    static Notification buildNotification(Context context, String title, String text) {
        PendingIntent contentIntent = null;
        Intent launch = context.getPackageManager().getLaunchIntentForPackage(context.getPackageName());
        if (launch != null) {
            int piFlags = Build.VERSION.SDK_INT >= Build.VERSION_CODES.M
                    ? PendingIntent.FLAG_IMMUTABLE : 0;
            contentIntent = PendingIntent.getActivity(context, 0, launch, piFlags);
        }

        return new NotificationCompat.Builder(context, CHANNEL_ID)
                .setSmallIcon(android.R.drawable.ic_popup_sync)
                .setContentTitle(title)
                .setContentText(text)
                .setOngoing(true)
                .setContentIntent(contentIntent)
                .build();
    }

    @Nullable
    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
