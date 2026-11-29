package com.nedim.ev;

import android.app.Activity;
import android.content.BroadcastReceiver;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.net.ConnectivityManager;
import android.net.NetworkInfo;
import android.net.Uri;
import android.os.Bundle;
import android.provider.Settings;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowManager;
import android.widget.FrameLayout;
import android.widget.HorizontalScrollView;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.Date;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;

/**
 * Projeksiyon için tek ekranlı, hafif ana ekran.
 * Kütüphane yok, animasyon yok, tek Activity.
 */
public class Home extends Activity {

    private static final Locale TR = new Locale("tr", "TR");
    private static final boolean TURKCE = "tr".equals(Locale.getDefault().getLanguage());

    /** Basit iki dilli metin: sistem dili Türkçe ise Türkçe, değilse İngilizce. */
    private static String t(String tr, String en) { return TURKCE ? tr : en; }

    // Ana kısayollar
    private static final String PKG_SMARTTUBE = "org.smarttube.stable";
    private static final String PKG_YOUTUBE = "com.google.android.youtube.tv";
    private static final String PKG_NETFLIX_TV = "com.netflix.ninja";
    private static final String PKG_NETFLIX = "com.netflix.mediaclient";
    private static final String PKG_PRIME = "com.amazon.amazonvideo.livingroom";
    private static final ComponentName HDMI =
            new ComponentName("com.android.rockchip.camera2", "com.android.rockchip.camera2.RockchipCamera2");
    private static final ComponentName MEDYA =
            new ComponentName("com.rockchips.mediacenter", "com.rockchips.mediacenter.activity.MainActivity");
    private static final ComponentName GORUNTU =
            new ComponentName("com.android.tv.settings", "com.shzhtxcz.txbox.MainActivity");
    private static final ComponentName AYARLAR =
            new ComponentName("com.android.tv.set", "com.android.tv.set.MainSettings");
    private static final ComponentName CAST =
            new ComponentName("com.bozee.usbdisplay", "com.bozee.usbdisplay.StartupActivity");
    private static final ComponentName WIFI =
            new ComponentName("com.android.tv.set", "com.android.tv.set.connectivity.NetworkActivity");

    // Uygulama listesinde gösterilmeyecekler (ana kısayollarda zaten var ya da gereksiz)
    private static final Set<String> GIZLI = new HashSet<>();
    static {
        GIZLI.add("com.nedim.ev");
        GIZLI.add(PKG_SMARTTUBE);
        GIZLI.add(PKG_NETFLIX);
        GIZLI.add(PKG_NETFLIX_TV);
        GIZLI.add(PKG_PRIME);
        GIZLI.add("com.android.tv.settings");
        GIZLI.add("com.android.tv.set");
        GIZLI.add("com.rockchips.mediacenter");
        GIZLI.add("com.android.rockchip.camera2");
        GIZLI.add("com.shzhtxcz.txbox.launcher");
        GIZLI.add("com.bozee.usbdisplay");
        GIZLI.add("com.invicttusx.developeroptions_v1_sca_ut_gtv");
    }

    private TextView saat, tarih, ag;
    private LinearLayout uygulamaSatiri;
    private View ilkKart;
    private boolean listeEski = true;

    private final BroadcastReceiver saatAlici = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) { saatiGuncelle(); }
    };
    private final BroadcastReceiver agAlici = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) { agiGuncelle(); }
    };
    private final BroadcastReceiver paketAlici = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) {
            listeEski = true;
            if (hasWindowFocus()) uygulamalariYukle();
        }
    };

    // ---- yardımcılar ----
    private int dp(float v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }

    private GradientDrawable kutu(int renk, float koseDp) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(renk);
        g.setCornerRadius(dp(koseDp));
        return g;
    }

    private TextView yazi(String s, float sp, int renk) {
        TextView t = new TextView(this);
        t.setText(s);
        t.setTextSize(TypedValue.COMPLEX_UNIT_SP, sp);
        t.setTextColor(renk);
        t.setIncludeFontPadding(false);
        return t;
    }

    /** Odaklanınca büyüyen ve beyaz çerçeve alan kart davranışı. */
    private void odakDavranisi(final View v, final GradientDrawable bg) {
        v.setFocusable(true);
        v.setClickable(true);
        v.setOnFocusChangeListener(new View.OnFocusChangeListener() {
            @Override public void onFocusChange(View view, boolean f) {
                bg.setStroke(f ? dp(3) : 0, Color.WHITE);
                float s = f ? 1.08f : 1f;
                view.setScaleX(s);
                view.setScaleY(s);
            }
        });
    }

    // ---- yaşam döngüsü ----
    @Override
    protected void onCreate(Bundle b) {
        super.onCreate(b);
        Window w = getWindow();
        w.addFlags(WindowManager.LayoutParams.FLAG_FULLSCREEN);
        w.getDecorView().setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY | View.SYSTEM_UI_FLAG_LAYOUT_STABLE);
        setContentView(arayuzKur());
        // the root view paints its own background: skip the window background (one less full-screen fill per frame)
        w.setBackgroundDrawable(null);

        IntentFilter pf = new IntentFilter();
        pf.addAction(Intent.ACTION_PACKAGE_ADDED);
        pf.addAction(Intent.ACTION_PACKAGE_REMOVED);
        pf.addAction(Intent.ACTION_PACKAGE_CHANGED);
        pf.addDataScheme("package");
        registerReceiver(paketAlici, pf);
    }

    @Override
    protected void onResume() {
        super.onResume();
        IntentFilter sf = new IntentFilter();
        sf.addAction(Intent.ACTION_TIME_TICK);
        sf.addAction(Intent.ACTION_TIME_CHANGED);
        sf.addAction(Intent.ACTION_TIMEZONE_CHANGED);
        registerReceiver(saatAlici, sf);
        registerReceiver(agAlici, new IntentFilter(ConnectivityManager.CONNECTIVITY_ACTION));
        saatiGuncelle();
        agiGuncelle();
        if ("1".equals(Prop.get("sys.ev.cast", ""))) Prop.set("sys.ev.cast", "0");
        if (listeEski) uygulamalariYukle();
    }

    @Override
    protected void onPause() {
        super.onPause();
        try { unregisterReceiver(saatAlici); } catch (Exception ignored) { }
        try { unregisterReceiver(agAlici); } catch (Exception ignored) { }
    }

    @Override
    protected void onDestroy() {
        try { unregisterReceiver(paketAlici); } catch (Exception ignored) { }
        super.onDestroy();
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        // Ana ekran tuşuna basılınca ilk karta dön
        if (ilkKart != null) ilkKart.requestFocus();
    }

    @Override
    public boolean onKeyDown(int keyCode, KeyEvent event) {
        if (keyCode == KeyEvent.KEYCODE_BACK) return true; // ana ekranda geri tuşu bir şey yapmasın
        return super.onKeyDown(keyCode, event);
    }

    @Override
    public void onBackPressed() { }

    // ---- arayüz ----
    private View arayuzKur() {
        FrameLayout kok = new FrameLayout(this);
        GradientDrawable arka = new GradientDrawable(GradientDrawable.Orientation.TL_BR,
                new int[]{0xFF0B0E14, 0xFF141A26, 0xFF0F1A24});
        kok.setBackground(arka);

        LinearLayout dikey = new LinearLayout(this);
        dikey.setOrientation(LinearLayout.VERTICAL);
        dikey.setPadding(dp(40), dp(26), dp(40), dp(18));
        dikey.setClipChildren(false);
        dikey.setClipToPadding(false);
        kok.setClipChildren(false);
        kok.addView(dikey, new FrameLayout.LayoutParams(-1, -1));

        // Üst bar: saat + tarih (sol), ağ durumu (sağ)
        LinearLayout ust = new LinearLayout(this);
        ust.setOrientation(LinearLayout.HORIZONTAL);
        ust.setGravity(Gravity.CENTER_VERTICAL);

        LinearLayout saatKutu = new LinearLayout(this);
        saatKutu.setOrientation(LinearLayout.VERTICAL);
        saat = yazi("--:--", 46, Color.WHITE);
        saat.setTypeface(Typeface.create("sans-serif-light", Typeface.NORMAL));
        tarih = yazi("", 15, 0xFF9AA4B2);
        tarih.setPadding(dp(2), dp(6), 0, 0);
        saatKutu.addView(saat);
        saatKutu.addView(tarih);
        ust.addView(saatKutu, new LinearLayout.LayoutParams(0, -2, 1));

        final GradientDrawable agBg = kutu(0x33FFFFFF, 18);
        ag = yazi("Ağ", 14, Color.WHITE);
        ag.setPadding(dp(16), dp(9), dp(16), dp(9));
        ag.setBackground(agBg);
        odakDavranisi(ag, agBg);
        ag.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) { bilesenAc(WIFI, Settings.ACTION_WIFI_SETTINGS); }
        });
        // long-press: toggle network debugging (vendor firmware leaves an unauthenticated root ADB port open)
        ag.setOnLongClickListener(new View.OnLongClickListener() {
            @Override public boolean onLongClick(View v) { agAdb(!agAdbAcik()); return true; }
        });
        ust.addView(ag);
        dikey.addView(ust);

        // Ana kartlar
        LinearLayout kartlar = new LinearLayout(this);
        kartlar.setOrientation(LinearLayout.HORIZONTAL);
        kartlar.setClipChildren(false);
        kartlar.setClipToPadding(false);
        kartlar.setPadding(0, dp(26), 0, 0);

        final String ytPkg = yuklu(PKG_SMARTTUBE) ? PKG_SMARTTUBE : (yuklu(PKG_YOUTUBE) ? PKG_YOUTUBE : null);

        if (ytPkg != null) {
            ilkKart = buyukKart(kartlar, "YouTube", ikon(ytPkg), null, 0xFFD32F2F, new View.OnClickListener() {
                @Override public void onClick(View v) { paketAc(ytPkg); }
            });
        }
        final String nf = yuklu(PKG_NETFLIX_TV) ? PKG_NETFLIX_TV : (yuklu(PKG_NETFLIX) ? PKG_NETFLIX : null);
        if (nf != null) {
            View k = buyukKart(kartlar, "Netflix", ikon(nf), null, 0xFF8E0A12, new View.OnClickListener() {
                @Override public void onClick(View v) { paketAc(nf); }
            });
            if (ilkKart == null) ilkKart = k;
        }
        if (yuklu(PKG_PRIME)) {
            buyukKart(kartlar, "Prime", ikon(PKG_PRIME), null, 0xFF0A4C8A, new View.OnClickListener() {
                @Override public void onClick(View v) { paketAc(PKG_PRIME); }
            });
        }
        // Cihaza özel kısayollar: bileşen yoksa kart gösterilmez (başka projeksiyonlarda da çalışsın diye)
        if (var(HDMI)) {
            View k = buyukKart(kartlar, "HDMI", null, "🔌", 0xFF3949AB, new View.OnClickListener() {
                @Override public void onClick(View v) { bilesenAc(HDMI, null); }
            });
            if (ilkKart == null) ilkKart = k;
        }
        if (var(MEDYA)) {
            buyukKart(kartlar, t("Medya", "Media"), null, "📁", 0xFF00796B, new View.OnClickListener() {
                @Override public void onClick(View v) { bilesenAc(MEDYA, null); }
            });
        }
        final boolean hysd = getPackageManager().resolveService(new Intent().setComponent(Yansitma.HYSD), 0) != null;
        if (hysd) {
            buyukKart(kartlar, t("Yansıtma", "Projection"), null, "📽", 0xFFE08E0B, new View.OnClickListener() {
                @Override public void onClick(View v) {
                    startActivity(new Intent(Home.this, Yansitma.class));
                }
            });
        } else if (var(GORUNTU)) {
            buyukKart(kartlar, t("Görüntü", "Picture"), null, "🔆", 0xFFE08E0B, new View.OnClickListener() {
                @Override public void onClick(View v) { bilesenAc(GORUNTU, null); }
            });
        }
        // Screen cast receiver (AirPlay / DLNA / phone app): only started when the user opens it
        if (var(CAST)) {
            buyukKart(kartlar, t("Yansıt", "Cast"), null, "📡", 0xFF6A1B9A, new View.OnClickListener() {
                @Override public void onClick(View v) {
                    Prop.set("sys.ev.cast", "1"); // boot rc stops the receiver again when this goes back to 0
                    bilesenAc(CAST, null);
                }
            });
        }
        View ayar = buyukKart(kartlar, t("Ayarlar", "Settings"), null, "⚙", 0xFF455A64, new View.OnClickListener() {
            @Override public void onClick(View v) { bilesenAc(AYARLAR, Settings.ACTION_SETTINGS); }
        });
        if (ilkKart == null) ilkKart = ayar;
        dikey.addView(kartlar);

        // Uygulamalar başlığı
        TextView baslik = yazi(t("Uygulamalar", "Apps"), 16, 0xFFB8C1CC);
        baslik.setPadding(dp(2), dp(28), 0, dp(10));
        dikey.addView(baslik);

        HorizontalScrollView kaydir = new HorizontalScrollView(this);
        kaydir.setHorizontalScrollBarEnabled(false);
        kaydir.setClipChildren(false);
        kaydir.setClipToPadding(false);
        kaydir.setPadding(dp(4), dp(6), dp(4), dp(6));
        uygulamaSatiri = new LinearLayout(this);
        uygulamaSatiri.setOrientation(LinearLayout.HORIZONTAL);
        uygulamaSatiri.setClipChildren(false);
        kaydir.addView(uygulamaSatiri);
        dikey.addView(kaydir, new LinearLayout.LayoutParams(-1, -2));

        // Alt ipucu
        TextView ipucu = yazi(t("Uygulamaya uzun bas: bilgi / kaldır", "Long-press an app: info / uninstall"), 12, 0xFF5F6B7A);
        ipucu.setPadding(dp(2), dp(10), 0, 0);
        dikey.addView(ipucu);

        ilkKart.post(new Runnable() {
            @Override public void run() { ilkKart.requestFocus(); }
        });
        return kok;
    }

    private View buyukKart(LinearLayout ebeveyn, String ad, Drawable ikon, String sembol, int renk,
                           View.OnClickListener tik) {
        final GradientDrawable bg = kutu(renk, 16);
        LinearLayout k = new LinearLayout(this);
        k.setOrientation(LinearLayout.VERTICAL);
        k.setGravity(Gravity.CENTER);
        k.setBackground(bg);
        k.setPadding(dp(8), dp(12), dp(8), dp(12));

        if (ikon != null) {
            ImageView iv = new ImageView(this);
            iv.setImageDrawable(ikon);
            k.addView(iv, new LinearLayout.LayoutParams(dp(46), dp(46)));
        } else {
            TextView s = yazi(sembol, 34, Color.WHITE);
            s.setGravity(Gravity.CENTER);
            k.addView(s, new LinearLayout.LayoutParams(dp(46), dp(46)));
        }
        TextView t = yazi(ad, 15, Color.WHITE);
        t.setTypeface(Typeface.DEFAULT_BOLD);
        t.setPadding(0, dp(10), 0, 0);
        t.setSingleLine(true);
        t.setGravity(Gravity.CENTER);
        k.addView(t, new LinearLayout.LayoutParams(-1, -2));

        odakDavranisi(k, bg);
        k.setOnClickListener(tik);

        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, dp(122), 1);
        lp.setMargins(dp(7), 0, dp(7), 0);
        ebeveyn.addView(k, lp);
        return k;
    }

    // ---- uygulama listesi ----
    private static class Uyg {
        String pkg, ad;
        Drawable ikon;
    }

    private void uygulamalariYukle() {
        listeEski = false;
        PackageManager pm = getPackageManager();
        List<Uyg> liste = new ArrayList<>();
        Set<String> gorulen = new HashSet<>();

        String[] kategoriler = {Intent.CATEGORY_LEANBACK_LAUNCHER, Intent.CATEGORY_LAUNCHER};
        for (String kat : kategoriler) {
            Intent i = new Intent(Intent.ACTION_MAIN).addCategory(kat);
            for (ResolveInfo ri : pm.queryIntentActivities(i, 0)) {
                String p = ri.activityInfo.packageName;
                if (GIZLI.contains(p) || !gorulen.add(p)) continue;
                Uyg u = new Uyg();
                u.pkg = p;
                u.ad = String.valueOf(ri.loadLabel(pm));
                u.ikon = ri.loadIcon(pm);
                liste.add(u);
            }
        }
        Collections.sort(liste, new Comparator<Uyg>() {
            @Override public int compare(Uyg a, Uyg b) { return a.ad.compareToIgnoreCase(b.ad); }
        });

        uygulamaSatiri.removeAllViews();
        for (final Uyg u : liste) {
            final GradientDrawable bg = kutu(0x22FFFFFF, 14);
            LinearLayout k = new LinearLayout(this);
            k.setOrientation(LinearLayout.VERTICAL);
            k.setGravity(Gravity.CENTER);
            k.setBackground(bg);
            k.setPadding(dp(6), dp(10), dp(6), dp(8));

            ImageView iv = new ImageView(this);
            iv.setImageDrawable(u.ikon);
            k.addView(iv, new LinearLayout.LayoutParams(dp(40), dp(40)));
            TextView t = yazi(u.ad, 12, 0xFFE6EBF0);
            t.setSingleLine(true);
            t.setGravity(Gravity.CENTER);
            t.setPadding(0, dp(8), 0, 0);
            k.addView(t, new LinearLayout.LayoutParams(-1, -2));

            odakDavranisi(k, bg);
            k.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) { paketAc(u.pkg); }
            });
            k.setOnLongClickListener(new View.OnLongClickListener() {
                @Override public boolean onLongClick(View v) {
                    Intent d = new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                            Uri.parse("package:" + u.pkg));
                    d.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                    try { startActivity(d); } catch (Exception e) { uyar("Açılamadı"); }
                    return true;
                }
            });

            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(dp(104), dp(92));
            lp.setMargins(dp(6), 0, dp(6), 0);
            uygulamaSatiri.addView(k, lp);
        }
    }

    // ---- durum ----
    private void saatiGuncelle() {
        Date d = new Date();
        Locale l = TURKCE ? TR : Locale.getDefault();
        saat.setText(new SimpleDateFormat("HH:mm", l).format(d));
        tarih.setText(new SimpleDateFormat(TURKCE ? "d MMMM EEEE" : "EEEE, d MMMM", l).format(d));
    }

    private void agiGuncelle() {
        ConnectivityManager cm = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
        NetworkInfo ni = cm == null ? null : cm.getActiveNetworkInfo();
        boolean bagli = ni != null && ni.isConnected();
        String s = bagli ? t("●  Bağlı", "●  Online") : t("○  Bağlantı yok", "○  Offline");
        if (agAdbAcik()) s += t("  ·  ⚠ ağ hata ayıklama açık", "  ·  ⚠ network debugging on");
        ag.setText(s);
        ag.setTextColor(bagli ? 0xFF9BE7A8 : 0xFFFF8A80);
    }

    private static final String ADB_PORT = "3268";

    private boolean agAdbAcik() {
        String p = Prop.get("service.adb.tcp.port", "");
        return "1".equals(Prop.get("persist.internet_adb_enable", "0")) || (p.length() > 0 && !p.startsWith("-") && !"0".equals(p));
    }

    private void agAdb(boolean ac) {
        boolean ok = Prop.set("persist.internet_adb_enable", ac ? "1" : "0")
                & Prop.set("service.adb.tcp.port", ac ? ADB_PORT : "-1");
        Prop.set("ctl.restart", "adbd");
        if (!ok) {
            uyar(t("Bu cihazda değiştirilemedi", "Could not change it on this device"));
        } else {
            uyar(ac ? t("Ağ hata ayıklama AÇIK (port " + ADB_PORT + ")", "Network debugging ON (port " + ADB_PORT + ")")
                    : t("Ağ hata ayıklama KAPALI", "Network debugging OFF"));
        }
        agiGuncelle();
    }

    // ---- başlatma ----
    private boolean yuklu(String pkg) {
        try {
            return getPackageManager().getApplicationInfo(pkg, 0).enabled;
        } catch (PackageManager.NameNotFoundException e) {
            return false;
        }
    }

    private boolean var(ComponentName c) {
        return getPackageManager().resolveActivity(new Intent(Intent.ACTION_MAIN).setComponent(c), 0) != null;
    }

    private Drawable ikon(String pkg) {
        try {
            return getPackageManager().getApplicationIcon(pkg);
        } catch (PackageManager.NameNotFoundException e) {
            return null;
        }
    }

    private void paketAc(String pkg) {
        PackageManager pm = getPackageManager();
        Intent i = pm.getLeanbackLaunchIntentForPackage(pkg);
        if (i == null) i = pm.getLaunchIntentForPackage(pkg);
        if (i == null) { uyar("Uygulama bulunamadı"); return; }
        i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        try { startActivity(i); } catch (Exception e) { uyar("Açılamadı"); }
    }

    private void bilesenAc(ComponentName c, String yedekAksiyon) {
        Intent i = new Intent(Intent.ACTION_MAIN).setComponent(c).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        try {
            startActivity(i);
        } catch (Exception e) {
            if (yedekAksiyon != null) {
                try {
                    startActivity(new Intent(yedekAksiyon).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
                    return;
                } catch (Exception ignored) { }
            }
            uyar("Açılamadı");
        }
    }

    private void uyar(String s) {
        Toast.makeText(this, s, Toast.LENGTH_SHORT).show();
    }
}
