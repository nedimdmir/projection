package com.nedim.ev;

import android.app.Activity;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.ServiceConnection;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.media.MediaCodecInfo;
import android.media.MediaCodecList;
import android.media.MediaDrm;
import android.os.Bundle;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.Parcel;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import java.util.Locale;
import java.util.UUID;

/**
 * Projection page: manual 4-corner keystone, focus motor, install mode, tilt, video/DRM info.
 * Talks to the vendor's exported AIDL service com.hysd.hyscreen.HYSDInterface (txcz firmware).
 */
public class Yansitma extends Activity {

    static final ComponentName HYSD = new ComponentName("com.android.tv.settings",
            "com.shzhtxcz.txbox.service.HYSDInterfaceApiService");
    private static final String DESC = "com.hysd.hyscreen.HYSDInterface";
    private static final int T_INIT = 2, T_MOTORF = 4, T_MOTORB = 5, T_MOTORS = 6, T_SETKEY = 8,
            T_SETCAST = 11, T_GETCAST = 12, T_GETANGLES = 13;

    private static final boolean TR = "tr".equals(Locale.getDefault().getLanguage());
    private static String t(String tr, String en) { return TR ? tr : en; }

    private IBinder hysd;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private SharedPreferences prefs;

    // inward offsets per corner: 0=LT 1=LB 2=RT 3=RB ; [x,y]
    private final int[][] off = new int[4][2];
    private int editing = -1;
    private final int[] steps = {1, 4, 10};
    private int stepIdx = 1;

    private final TextView[] cornerViews = new TextView[4];
    private final GradientDrawable[] cornerBg = new GradientDrawable[4];
    private TextView durum, adim, bilgi;

    // ---- auto keystone (vendor TaitouService: accelerometer based, needs a calibration angle) ----
    private static final String P_ENABLE = "persist.txcz.tt.enable", P_CAL = "persist.txcz.tt.angle",
            P_CALSTATE = "persist.txcz.tt.bdstate", P_PRE = "persist.txcz.tt.preAngle";
    private android.hardware.SensorManager sm;
    private volatile int canliAci = Integer.MIN_VALUE;
    private TextView otoDurum, otoAcKapa;
    private GradientDrawable otoBg;
    private final android.hardware.SensorEventListener sensor = new android.hardware.SensorEventListener() {
        @Override public void onSensorChanged(android.hardware.SensorEvent e) {
            float x = e.values[0], y = e.values[1], z = e.values[2];
            float g = (float) Math.sqrt(x * x + y * y + z * z);
            if (g < 1f) return;
            boolean rev = "true".equals(Prop.get("persist.sys.automatic.reverse", "nu"));
            double a = Math.toDegrees(Math.asin((rev ? x : -y) / g)); // same formula as the vendor service
            canliAci = (int) Math.round(a);
        }
        @Override public void onAccuracyChanged(android.hardware.Sensor s, int a) { }
    };
    private final Runnable otoYenile = new Runnable() {
        @Override public void run() { otoGuncelle(); ui.postDelayed(this, 700); }
    };
    private final TextView[] modBtn = new TextView[4];
    private final GradientDrawable[] modBg = new GradientDrawable[4];
    private static final int[] MOD_CODE = {-2, -4, -3, -5};

    private final ServiceConnection conn = new ServiceConnection() {
        @Override public void onServiceConnected(ComponentName n, IBinder b) {
            hysd = b;
            call(T_INIT);
            durum.setText(t("Bağlı: projeksiyon servisi", "Connected: projector service"));
            modlariGuncelle();
        }
        @Override public void onServiceDisconnected(ComponentName n) { hysd = null; }
    };

    private int dp(float v) {
        return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }

    private TextView yazi(String s, float sp, int c) {
        TextView v = new TextView(this);
        v.setText(s);
        v.setTextSize(TypedValue.COMPLEX_UNIT_SP, sp);
        v.setTextColor(c);
        return v;
    }

    private GradientDrawable kutu(int c, float r) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(c);
        g.setCornerRadius(dp(r));
        return g;
    }

    private TextView dugme(String s, final GradientDrawable bg) {
        final TextView b = yazi(s, 14, Color.WHITE);
        b.setGravity(Gravity.CENTER);
        b.setPadding(dp(12), dp(9), dp(12), dp(9));
        b.setBackground(bg);
        b.setFocusable(true);
        b.setClickable(true);
        b.setOnFocusChangeListener(new View.OnFocusChangeListener() {
            @Override public void onFocusChange(View v, boolean f) { bg.setStroke(f ? dp(3) : 0, Color.WHITE); }
        });
        return b;
    }

    // ---------- binder ----------
    private int call(int code, int... args) {
        if (hysd == null) return -1;
        Parcel d = Parcel.obtain(), r = Parcel.obtain();
        try {
            d.writeInterfaceToken(DESC);
            for (int a : args) d.writeInt(a);
            hysd.transact(code, d, r, 0);
            r.readException();
            return r.readInt();
        } catch (Exception e) {
            return -1;
        } finally {
            d.recycle();
            r.recycle();
        }
    }

    private float[] angles() {
        if (hysd == null) return null;
        Parcel d = Parcel.obtain(), r = Parcel.obtain();
        try {
            d.writeInterfaceToken(DESC);
            hysd.transact(T_GETANGLES, d, r, 0);
            r.readException();
            return r.createFloatArray();
        } catch (Exception e) {
            return null;
        } finally {
            d.recycle();
            r.recycle();
        }
    }

    private void anahtariUygula() {
        // setkey(ltx, lty, lbx, lby, rbx, rby, rtx, rty)
        call(T_SETKEY, off[0][0], off[0][1], off[1][0], off[1][1], off[3][0], off[3][1], off[2][0], off[2][1]);
        SharedPreferences.Editor e = prefs.edit();
        for (int i = 0; i < 4; i++) {
            e.putInt("x" + i, off[i][0]);
            e.putInt("y" + i, off[i][1]);
        }
        e.apply();
        koseleriGuncelle();
    }

    // ---------- lifecycle ----------
    @Override
    protected void onCreate(Bundle b) {
        super.onCreate(b);
        prefs = getSharedPreferences("keystone", MODE_PRIVATE);
        for (int i = 0; i < 4; i++) {
            off[i][0] = prefs.getInt("x" + i, 0);
            off[i][1] = prefs.getInt("y" + i, 0);
        }
        setContentView(arayuz());
        try {
            bindService(new Intent().setComponent(HYSD), conn, Context.BIND_AUTO_CREATE);
        } catch (Exception e) {
            durum.setText(t("Projeksiyon servisi bulunamadı", "Projector service not found"));
        }
        new Thread(new Runnable() { @Override public void run() { videoBilgisi(); } }).start();
    }

    @Override
    protected void onResume() {
        super.onResume();
        sm = (android.hardware.SensorManager) getSystemService(SENSOR_SERVICE);
        android.hardware.Sensor acc = sm == null ? null : sm.getDefaultSensor(android.hardware.Sensor.TYPE_ACCELEROMETER);
        if (acc != null) sm.registerListener(sensor, acc, android.hardware.SensorManager.SENSOR_DELAY_UI);
        ui.post(otoYenile);
    }

    @Override
    protected void onPause() {
        if (sm != null) sm.unregisterListener(sensor);
        ui.removeCallbacks(otoYenile);
        super.onPause();
    }

    // ---------- auto keystone ----------
    private void otoGuncelle() {
        if (otoDurum == null) return;
        boolean acik = "1".equals(Prop.get(P_ENABLE, "0"));
        boolean kal = "1".equals(Prop.get(P_CALSTATE, "0"));
        String aci = canliAci == Integer.MIN_VALUE ? "—" : canliAci + "°";
        otoDurum.setText(t("Eğim: ", "Tilt: ") + aci + "   ·   " + t("Kalibrasyon: ", "Calibration: ")
                + (kal ? Prop.get(P_CAL, "?") + "°" : t("yok — cihazı duvara düz çevirip 'Kalibre et'", "none — face the wall straight and press 'Calibrate'")));
        otoAcKapa.setText(t("Otomatik: ", "Auto: ") + (acik ? t("AÇIK", "ON") : t("KAPALI", "OFF")));
        otoBg.setColor(acik ? 0xFF2E7D32 : 0xFF2B3647);
    }

    private void yazilamadi() {
        android.widget.Toast.makeText(this, t("Bu cihaz ayarın değiştirilmesine izin vermiyor", "This device does not allow changing the setting"), android.widget.Toast.LENGTH_LONG).show();
    }

    private void otoAcKapat() {
        boolean acik = "1".equals(Prop.get(P_ENABLE, "0"));
        if (!Prop.set(P_ENABLE, acik ? "0" : "1")) yazilamadi();
        otoGuncelle();
    }

    private void kalibreEt() {
        if (canliAci == Integer.MIN_VALUE) return;
        boolean ok = Prop.set(P_CAL, String.valueOf(canliAci)) && Prop.set(P_CALSTATE, "1");
        if (!ok) { yazilamadi(); return; }
        // calibration = straight on the wall: no correction at this angle
        for (int[] o : off) { o[0] = 0; o[1] = 0; }
        anahtariUygula();
        Prop.set(P_PRE, String.valueOf(canliAci));
        android.widget.Toast.makeText(this, t("Kalibre edildi: ", "Calibrated: ") + canliAci + "°", android.widget.Toast.LENGTH_SHORT).show();
        otoGuncelle();
    }

    /** clear manual corners and let the vendor service re-apply its tilt correction now */
    private void simdiOtomatik() {
        if (!"1".equals(Prop.get(P_CALSTATE, "0"))) { kalibreEt(); return; }
        if (!"1".equals(Prop.get(P_ENABLE, "0"))) Prop.set(P_ENABLE, "1");
        for (int[] o : off) { o[0] = 0; o[1] = 0; }
        anahtariUygula();
        // a stale "previous angle" makes the service see a change and recompute within ~1 s
        int far = (canliAci == Integer.MIN_VALUE ? 0 : canliAci) + 30;
        if (!Prop.set(P_PRE, String.valueOf(far))) yazilamadi();
        otoGuncelle();
    }

    @Override
    protected void onDestroy() {
        call(T_MOTORS);
        try { unbindService(conn); } catch (Exception ignored) { }
        ui.removeCallbacksAndMessages(null);
        super.onDestroy();
    }

    // ---------- UI ----------
    private View arayuz() {
        FrameLayout kok = new FrameLayout(this);
        kok.setBackgroundColor(0xFF0E131B);
        ScrollView sv = new ScrollView(this);
        sv.setFillViewport(true);
        kok.addView(sv);

        LinearLayout ana = new LinearLayout(this);
        ana.setOrientation(LinearLayout.VERTICAL);
        ana.setPadding(dp(36), dp(22), dp(36), dp(22));
        sv.addView(ana);

        TextView baslik = yazi(t("Yansıtma", "Projection"), 26, Color.WHITE);
        baslik.setTypeface(Typeface.create("sans-serif-light", Typeface.NORMAL));
        ana.addView(baslik);
        durum = yazi(t("Projeksiyon servisine bağlanılıyor…", "Connecting to projector service…"), 13, 0xFF8B97A6);
        ana.addView(durum);

        LinearLayout satir = new LinearLayout(this);
        satir.setOrientation(LinearLayout.HORIZONTAL);
        satir.setPadding(0, dp(16), 0, 0);
        ana.addView(satir);

        // ---- left: 4-corner keystone ----
        LinearLayout sol = new LinearLayout(this);
        sol.setOrientation(LinearLayout.VERTICAL);
        satir.addView(sol, new LinearLayout.LayoutParams(0, -2, 1.15f));
        sol.addView(yazi(t("Köşe düzeltme (4 nokta)", "Corner correction (4-point)"), 16, 0xFFE6EBF0));
        TextView ipucu = yazi(t("Köşeyi seç → OK → yön tuşlarıyla taşı → OK", "Pick a corner → OK → move with arrows → OK"), 12, 0xFF8B97A6);
        ipucu.setPadding(0, dp(2), 0, dp(8));
        sol.addView(ipucu);

        FrameLayout ekran = new FrameLayout(this);
        GradientDrawable ekranBg = kutu(0xFF1A2230, 10);
        ekranBg.setStroke(dp(1), 0xFF3A4658);
        ekran.setBackground(ekranBg);
        sol.addView(ekran, new LinearLayout.LayoutParams(-1, dp(190)));
        int[] grav = {Gravity.TOP | Gravity.LEFT, Gravity.BOTTOM | Gravity.LEFT, Gravity.TOP | Gravity.RIGHT, Gravity.BOTTOM | Gravity.RIGHT};
        for (int i = 0; i < 4; i++) {
            final int k = i;
            cornerBg[i] = kutu(0xFF2B3647, 10);
            final TextView c = dugme("", cornerBg[i]);
            c.setMinWidth(dp(118));
            cornerViews[i] = c;
            FrameLayout.LayoutParams lp = new FrameLayout.LayoutParams(-2, -2, grav[i]);
            lp.setMargins(dp(10), dp(10), dp(10), dp(10));
            ekran.addView(c, lp);
            c.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) {
                    editing = (editing == k) ? -1 : k;
                    koseleriGuncelle();
                }
            });
            c.setOnKeyListener(new View.OnKeyListener() {
                @Override public boolean onKey(View v, int code, KeyEvent e) {
                    if (editing != k || e.getAction() != KeyEvent.ACTION_DOWN) return false;
                    int s = steps[stepIdx];
                    boolean solK = (k == 0 || k == 1), ustK = (k == 0 || k == 2);
                    switch (code) {
                        case KeyEvent.KEYCODE_DPAD_LEFT:  off[k][0] += solK ? -s : s; break;
                        case KeyEvent.KEYCODE_DPAD_RIGHT: off[k][0] += solK ? s : -s; break;
                        case KeyEvent.KEYCODE_DPAD_UP:    off[k][1] += ustK ? -s : s; break;
                        case KeyEvent.KEYCODE_DPAD_DOWN:  off[k][1] += ustK ? s : -s; break;
                        case KeyEvent.KEYCODE_BACK: editing = -1; koseleriGuncelle(); return true;
                        default: return false;
                    }
                    off[k][0] = Math.max(-200, Math.min(400, off[k][0]));
                    off[k][1] = Math.max(-200, Math.min(400, off[k][1]));
                    anahtariUygula();
                    return true;
                }
            });
        }
        TextView orta = yazi(t("perde", "screen"), 13, 0xFF56657A);
        ekran.addView(orta, new FrameLayout.LayoutParams(-2, -2, Gravity.CENTER));

        LinearLayout altSatir = new LinearLayout(this);
        altSatir.setPadding(0, dp(10), 0, 0);
        sol.addView(altSatir);
        final GradientDrawable adimBg = kutu(0xFF2B3647, 10);
        adim = dugme("", adimBg);
        adimYaz();
        adim.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) { stepIdx = (stepIdx + 1) % steps.length; adimYaz(); }
        });
        altSatir.addView(adim);
        TextView sifirla = dugme(t("Sıfırla", "Reset"), kutu(0xFF5A2B2B, 10));
        sifirla.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                for (int[] o : off) { o[0] = 0; o[1] = 0; }
                editing = -1;
                anahtariUygula();
            }
        });
        LinearLayout.LayoutParams slp = new LinearLayout.LayoutParams(-2, -2);
        slp.setMargins(dp(10), 0, 0, 0);
        altSatir.addView(sifirla, slp);

        // ---- right: mode, focus, info ----
        LinearLayout sag = new LinearLayout(this);
        sag.setOrientation(LinearLayout.VERTICAL);
        sag.setPadding(dp(28), 0, 0, 0);
        satir.addView(sag, new LinearLayout.LayoutParams(0, -2, 1f));

        sag.addView(yazi(t("Montaj", "Mounting"), 16, 0xFFE6EBF0));
        String[] modAd = {t("Masa · önden", "Table · front"), t("Masa · arkadan", "Table · rear"),
                t("Tavan · önden", "Ceiling · front"), t("Tavan · arkadan", "Ceiling · rear")};
        LinearLayout m1 = new LinearLayout(this), m2 = new LinearLayout(this);
        m1.setPadding(0, dp(8), 0, dp(8));
        sag.addView(m1);
        sag.addView(m2);
        for (int i = 0; i < 4; i++) {
            final int k = i;
            modBg[i] = kutu(0xFF2B3647, 10);
            modBtn[i] = dugme(modAd[i], modBg[i]);
            modBtn[i].setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) {
                    call(T_SETCAST, MOD_CODE[k]);
                    for (int[] o : off) { o[0] = 0; o[1] = 0; }
                    anahtariUygula();
                    modlariGuncelle();
                }
            });
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, -2, 1);
            lp.setMargins(0, 0, dp(8), 0);
            (i < 2 ? m1 : m2).addView(modBtn[i], lp);
        }

        TextView odakBaslik = yazi(t("Odak", "Focus"), 16, 0xFFE6EBF0);
        odakBaslik.setPadding(0, dp(16), 0, dp(8));
        sag.addView(odakBaslik);
        final GradientDrawable odakBg = kutu(0xFF1F4E79, 12);
        TextView odak = dugme(t("◀   basılı tut   ▶", "◀   hold   ▶"), odakBg);
        odak.setTextSize(TypedValue.COMPLEX_UNIT_SP, 18);
        odak.setOnKeyListener(new View.OnKeyListener() {
            @Override public boolean onKey(View v, int code, KeyEvent e) {
                if (code != KeyEvent.KEYCODE_DPAD_LEFT && code != KeyEvent.KEYCODE_DPAD_RIGHT) return false;
                if (e.getAction() == KeyEvent.ACTION_DOWN && e.getRepeatCount() == 0) {
                    call(code == KeyEvent.KEYCODE_DPAD_RIGHT ? T_MOTORF : T_MOTORB);
                } else if (e.getAction() == KeyEvent.ACTION_UP) {
                    call(T_MOTORS);
                }
                return true;
            }
        });
        sag.addView(odak, new LinearLayout.LayoutParams(-1, dp(52)));


        TextView otoBaslik = yazi(t("Otomatik düzeltme (duvar)", "Auto keystone (wall)"), 16, 0xFFE6EBF0);
        otoBaslik.setPadding(0, dp(16), 0, dp(4));
        sag.addView(otoBaslik);
        otoDurum = yazi("", 12, 0xFF8B97A6);
        otoDurum.setPadding(0, 0, 0, dp(8));
        sag.addView(otoDurum);
        LinearLayout otoSatir = new LinearLayout(this);
        sag.addView(otoSatir);
        otoBg = kutu(0xFF2B3647, 10);
        otoAcKapa = dugme("", otoBg);
        otoAcKapa.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { otoAcKapat(); } });
        TextView kalibre = dugme(t("Kalibre et", "Calibrate"), kutu(0xFF2B3647, 10));
        kalibre.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { kalibreEt(); } });
        TextView simdi = dugme(t("Şimdi düzelt", "Fix now"), kutu(0xFF1F4E79, 10));
        simdi.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { simdiOtomatik(); } });
        TextView[] ob = {otoAcKapa, kalibre, simdi};
        for (TextView b : ob) {
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, -2, 1);
            lp.setMargins(0, 0, dp(8), 0);
            otoSatir.addView(b, lp);
        }

        TextView uretici = dugme(t("Üretici ayarları (oran, yakınlaştırma)", "Vendor settings (ratio, zoom)"), kutu(0xFF2B3647, 10));
        uretici.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        uretici.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                try {
                    startActivity(new Intent(Intent.ACTION_MAIN).setComponent(
                            new ComponentName("com.android.tv.settings", "com.shzhtxcz.txbox.MainActivity"))
                            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
                } catch (Exception ignored) { }
            }
        });
        LinearLayout.LayoutParams ulp = new LinearLayout.LayoutParams(-1, -2);
        ulp.setMargins(0, dp(12), 0, 0);
        sag.addView(uretici, ulp);

        // ---- bottom: video / DRM info ----
        TextView vb = yazi(t("Video ve DRM", "Video and DRM"), 16, 0xFFE6EBF0);
        vb.setPadding(0, dp(18), 0, dp(6));
        ana.addView(vb);
        bilgi = yazi(t("Okunuyor…", "Reading…"), 13, 0xFFB8C1CC);
        bilgi.setBackground(kutu(0xFF151C27, 10));
        bilgi.setPadding(dp(14), dp(10), dp(14), dp(10));
        ana.addView(bilgi);

        koseleriGuncelle();
        cornerViews[0].post(new Runnable() { @Override public void run() { cornerViews[0].requestFocus(); } });
        return kok;
    }

    private void adimYaz() {
        adim.setText(t("Adım: ", "Step: ") + steps[stepIdx] + " px");
    }

    private void koseleriGuncelle() {
        String[] ad = {t("Sol üst", "Top left"), t("Sol alt", "Bottom left"), t("Sağ üst", "Top right"), t("Sağ alt", "Bottom right")};
        for (int i = 0; i < 4; i++) {
            cornerViews[i].setText(ad[i] + "\n" + off[i][0] + ", " + off[i][1]);
            cornerBg[i].setColor(editing == i ? 0xFFE08E0B : 0xFF2B3647);
        }
    }

    private void modlariGuncelle() {
        int c = call(T_GETCAST);
        for (int i = 0; i < 4; i++) {
            modBg[i].setColor(c == MOD_CODE[i] ? 0xFF2E7D32 : 0xFF2B3647);
        }
    }

    // ---------- video / DRM capabilities ----------
    private void videoBilgisi() {
        final StringBuilder sb = new StringBuilder();
        try {
            MediaDrm d = new MediaDrm(new UUID(0xEDEF8BA979D64ACEL, 0xA3C827DCD51D21EDL));
            String lvl = d.getPropertyString("securityLevel");
            String hdcp = "";
            try { hdcp = d.getPropertyString("maxHdcpLevel"); } catch (Exception ignored) { }
            sb.append("Widevine: ").append(lvl);
            if (hdcp.length() > 0) sb.append(" · HDCP ").append(hdcp);
            sb.append("  →  ").append("L1".equals(lvl)
                    ? t("Netflix/Prime HD destekli", "Netflix/Prime HD capable")
                    : t("Netflix/Prime en fazla SD (~480p) verir", "Netflix/Prime limited to SD (~480p)"));
            d.close();
        } catch (Throwable e) {
            sb.append("Widevine: ").append(t("yok", "none"));
        }
        int maxW = 0, maxH = 0;
        String best = "";
        boolean vp9 = false, av1 = false, hevc = false;
        for (MediaCodecInfo ci : new MediaCodecList(MediaCodecList.ALL_CODECS).getCodecInfos()) {
            if (ci.isEncoder() || !isHw(ci)) continue;
            for (String ty : ci.getSupportedTypes()) {
                if (!ty.startsWith("video/")) continue;
                if (ty.contains("vp9")) vp9 = true;
                if (ty.contains("av01")) av1 = true;
                if (ty.contains("hevc")) hevc = true;
                try {
                    MediaCodecInfo.VideoCapabilities vc = ci.getCapabilitiesForType(ty).getVideoCapabilities();
                    int w = vc.getSupportedWidths().getUpper(), h = vc.getSupportedHeights().getUpper();
                    if ((long) w * h > (long) maxW * maxH) { maxW = w; maxH = h; best = ty; }
                } catch (Exception ignored) { }
            }
        }
        android.util.DisplayMetrics dm = new android.util.DisplayMetrics();
        getWindowManager().getDefaultDisplay().getRealMetrics(dm);
        sb.append("\n").append(t("Donanım çözücü: ", "Hardware decoder: "))
                .append("H.264").append(hevc ? " · HEVC" : "").append(vp9 ? " · VP9" : "").append(av1 ? " · AV1" : "")
                .append(" · max ").append(maxW).append("×").append(maxH)
                .append("\n").append(t("Panel: ", "Panel: ")).append(dm.widthPixels).append("×").append(dm.heightPixels)
                .append(maxH >= 2160 ? "" : t("  →  4K bu donanımda oynatılamaz; en iyi sonuç 720p/1080p H.264",
                        "  →  4K cannot play on this hardware; best results at 720p/1080p H.264"));
        android.util.Log.i("EvInfo", sb.toString().replace("\n", " | "));
        ui.post(new Runnable() { @Override public void run() { bilgi.setText(sb.toString()); } });
    }

    private static boolean isHw(MediaCodecInfo ci) {
        String n = ci.getName().toLowerCase(Locale.US);
        return !(n.startsWith("omx.google.") || n.startsWith("c2.android.") || n.contains(".sw."));
    }
}
