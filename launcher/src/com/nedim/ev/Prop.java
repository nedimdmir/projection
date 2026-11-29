package com.nedim.ev;

import java.lang.reflect.Method;

/**
 * Minimal system property access.
 * Reads always work. Writes only succeed on firmware where SELinux allows it (e.g. txcz "userdebug"
 * builds run SELinux in permissive mode); callers must check the return value.
 */
final class Prop {
    private Prop() { }

    static String get(String key, String def) {
        try {
            Class<?> c = Class.forName("android.os.SystemProperties");
            Method m = c.getMethod("get", String.class, String.class);
            return (String) m.invoke(null, key, def);
        } catch (Throwable t) {
            return def;
        }
    }

    static int getInt(String key, int def) {
        try {
            return Integer.parseInt(get(key, String.valueOf(def)).trim());
        } catch (NumberFormatException e) {
            return def;
        }
    }

    /** @return true when the value is in place afterwards */
    static boolean set(String key, String value) {
        try {
            Class<?> c = Class.forName("android.os.SystemProperties");
            c.getMethod("set", String.class, String.class).invoke(null, key, value);
        } catch (Throwable ignored) { }
        if (value.equals(get(key, null))) return true;
        try {
            Process p = Runtime.getRuntime().exec(new String[]{"/system/bin/setprop", key, value});
            p.waitFor();
        } catch (Throwable ignored) { }
        return value.equals(get(key, null));
    }
}
