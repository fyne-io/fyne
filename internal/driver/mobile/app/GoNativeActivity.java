package org.golang.app;

import android.app.Activity;
import android.app.AlarmManager;
import android.app.NativeActivity;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.ClipData;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ActivityInfo;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.graphics.Rect;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.text.Editable;
import android.text.InputType;
import android.text.TextWatcher;
import android.text.method.DigitsKeyListener;
import android.text.method.TextKeyListener;
import android.util.Log;
import android.view.Gravity;
import android.view.KeyCharacterMap;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.WindowInsetsController;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputMethodManager;
import android.view.KeyEvent;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.TextView;
import android.widget.TextView.OnEditorActionListener;
import java.security.KeyStore;
import java.util.ArrayList;
import java.util.List;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

public class GoNativeActivity extends NativeActivity {
	private static GoNativeActivity goNativeActivity;
	private static final int FILE_OPEN_CODE = 1;
	private static final int FILE_SAVE_CODE = 2;

	private static final int DEFAULT_INPUT_TYPE = InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;

	private static final int UNCONFIGURED_KEYBOARD_CODE = -1;
	private static final int DEFAULT_KEYBOARD_CODE = 0;
	private static final int SINGLELINE_KEYBOARD_CODE = 1;
	private static final int NUMBER_KEYBOARD_CODE = 2;
	private static final int PASSWORD_KEYBOARD_CODE = 3;

    private native void filePickerReturned(String str);
    private native void insetsChanged(int top, int bottom, int left, int right);
    private native void keyboardTyped(String str);
    private native void keyboardDelete();
    private native void backPressed();
    private native void setDarkMode(boolean dark);

	private EditText mTextEdit;
	private boolean ignoreKey = false;
	private boolean keyboardUp = false;
	private int configuredKeyboardType = UNCONFIGURED_KEYBOARD_CODE;

	// Hoisted out of doShowKeyboard / setupEntry to avoid nested anonymous
	// classes (Runnable -> Listener). javac stores a `MethodParameters`
	// attribute with an empty name on the synthetic `this$1` parameter of a
	// nested anonymous class's constructor; older D8 / R8 versions
	// (e.g. AOSP build-tools 3.3) NPE while reading that attribute.
	private final OnEditorActionListener mEditorActionListener = new OnEditorActionListener() {
		@Override
		public boolean onEditorAction(TextView v, int actionId, KeyEvent event) {
			if (actionId == EditorInfo.IME_ACTION_DONE) {
				keyboardTyped("\n");
			}
			return false;
		}
	};

	private final TextWatcher mTextWatcher = new TextWatcher() {
		@Override
		public void onTextChanged(CharSequence s, int start, int before, int count) {
			if (ignoreKey) {
				return;
			}
			if (count > 0) {
				keyboardTyped(s.subSequence(start, start + count).toString());
			}
		}

		@Override
		public void beforeTextChanged(CharSequence s, int start, int count, int after) {
			if (ignoreKey) {
				return;
			}
			if (count > 0) {
				for (int i = 0; i < count; i++) {
					keyboardDelete();
				}
			}
		}

		@Override
		public void afterTextChanged(Editable s) {
			// always place one character so all keyboards can send backspace
			if (s.length() < 1) {
				ignoreKey = true;
				mTextEdit.setText(" ");
				mTextEdit.setSelection(mTextEdit.getText().length());
				ignoreKey = false;
			}
		}
	};

	// Accessibility – real-view overlay approach.
	private static FrameLayout mA11yContainer;

	// Staging buffer – written by Go threads, consumed on the UI thread.
	private static final List<int[]>  sStagingData   = new ArrayList<>();
	private static final List<String> sStagingLabels = new ArrayList<>();
	// Signature of the last committed layout; skip UI work when nothing changed.
	private static String sLastCommittedSignature = null;

	public GoNativeActivity() {
		super();
		goNativeActivity = this;
	}

	String getTmpdir() {
		return getCacheDir().getAbsolutePath();
	}

	void updateLayout() {
	    try {
            WindowInsets insets = getWindow().getDecorView().getRootWindowInsets();
            if (insets == null) {
                return;
            }

            insetsChanged(insets.getSystemWindowInsetTop(), insets.getSystemWindowInsetBottom(),
                insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetRight());
        } catch (java.lang.NoSuchMethodError e) {
    	    Rect insets = new Rect();
            getWindow().getDecorView().getWindowVisibleDisplayFrame(insets);

            View view = findViewById(android.R.id.content).getRootView();
            insetsChanged(insets.top, view.getHeight() - insets.height() - insets.top,
                insets.left, view.getWidth() - insets.width() - insets.left);
        }
    }

    static void showKeyboard(int keyboardType) {
        goNativeActivity.doShowKeyboard(keyboardType);
        goNativeActivity.keyboardUp = true;
    }

    void doShowKeyboard(final int keyboardType) {
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                if (keyboardType != configuredKeyboardType) {
                    configureKeyboard(keyboardType);
                    configuredKeyboardType = keyboardType;
                }

                mTextEdit.setVisibility(View.VISIBLE);
                mTextEdit.bringToFront();
                mTextEdit.requestFocus();

                InputMethodManager m = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
                m.showSoftInput(mTextEdit, 0);
            }
        });
    }

    private void configureKeyboard(int keyboardType) {
        int imeOptions = EditorInfo.IME_FLAG_NO_ENTER_ACTION;
        int inputType = DEFAULT_INPUT_TYPE;
        String keys = "";
        switch (keyboardType) {
            case DEFAULT_KEYBOARD_CODE:
                imeOptions = EditorInfo.IME_FLAG_NO_ENTER_ACTION;
                break;
            case SINGLELINE_KEYBOARD_CODE:
                imeOptions = EditorInfo.IME_ACTION_DONE;
                break;
            case NUMBER_KEYBOARD_CODE:
                imeOptions = EditorInfo.IME_ACTION_DONE;
                inputType |= InputType.TYPE_CLASS_NUMBER | InputType.TYPE_NUMBER_VARIATION_NORMAL;
                keys = "0123456789.,-' "; // work around android bug where some number keys are blocked
                break;
            case PASSWORD_KEYBOARD_CODE:
                imeOptions = EditorInfo.IME_ACTION_DONE;
                inputType |= InputType.TYPE_TEXT_VARIATION_PASSWORD;
                break;
            default:
                Log.e("Fyne", "unknown keyboard type, use default");
        }
        mTextEdit.setImeOptions(imeOptions|EditorInfo.IME_FLAG_NO_FULLSCREEN);
        if (keys.isEmpty() && configuredKeyboardType == NUMBER_KEYBOARD_CODE) {
            mTextEdit.setKeyListener(TextKeyListener.getInstance(false, TextKeyListener.Capitalize.NONE));
        }
        mTextEdit.setInputType(inputType);
        if (!keys.isEmpty()) {
            mTextEdit.setKeyListener(DigitsKeyListener.getInstance(keys));
        }

        mTextEdit.setOnEditorActionListener(mEditorActionListener);

        // always place one character so all keyboards can send backspace
        ignoreKey = true;
        mTextEdit.setText(" ");
        mTextEdit.setSelection(mTextEdit.getText().length());
        ignoreKey = false;
    }

    static void hideKeyboard() {
        goNativeActivity.doHideKeyboard();
        goNativeActivity.keyboardUp = false;
    }

    void doHideKeyboard() {
        InputMethodManager imm = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
        View view = findViewById(android.R.id.content).getRootView();
        imm.hideSoftInputFromWindow(view.getWindowToken(), 0);

        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                mTextEdit.setVisibility(View.GONE);
            }
        });
    }

    static void showFileOpen(String mimes) {
        goNativeActivity.doShowFileOpen(mimes);
    }

    void doShowFileOpen(String mimes) {
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        if ("application/x-directory".equals(mimes) && Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
            intent = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE); // ask for a directory picker if OS supports it
            intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            intent.addFlags(Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION);
        } else if (mimes.contains("|") && Build.VERSION.SDK_INT >= Build.VERSION_CODES.KITKAT) {
            intent.setType("*/*");
            intent.putExtra(Intent.EXTRA_MIME_TYPES, mimes.split("\\|"));
            intent.addCategory(Intent.CATEGORY_OPENABLE);
        } else {
            intent.setType(mimes);
            intent.addCategory(Intent.CATEGORY_OPENABLE);
        }
        startActivityForResult(Intent.createChooser(intent, "Open File"), FILE_OPEN_CODE);
    }

    static void showFileSave(String mimes, String filename) {
        goNativeActivity.doShowFileSave(mimes, filename);
    }

    void doShowFileSave(String mimes, String filename) {
        Intent intent = new Intent(Intent.ACTION_CREATE_DOCUMENT);
        if (mimes.contains("|") && Build.VERSION.SDK_INT >= Build.VERSION_CODES.KITKAT) {
            intent.setType("*/*");
            intent.putExtra(Intent.EXTRA_MIME_TYPES, mimes.split("\\|"));
        } else {
            intent.setType(mimes);
        }
        intent.putExtra(Intent.EXTRA_TITLE, filename);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        startActivityForResult(Intent.createChooser(intent, "Save File"), FILE_SAVE_CODE);
    }

    // -------------------------------------------------------------------------
    // Sharing files with other apps.
    //
    // The files have been copied to the folder that FyneShareProvider serves, the
    // paths are relative to it and separated by a new line. That provider must be
    // declared in AndroidManifest.xml, see FyneShareProvider for the element that
    // the packaging tool emits. If it is not registered the call returns false and
    // the Go layer presents its own share dialog instead.
    // -------------------------------------------------------------------------

    static boolean shareFiles(String title, String text, String paths, String mime) {
        if (goNativeActivity == null) {
            return false;
        }
        return goNativeActivity.doShareFiles(title, text, paths, mime);
    }

    boolean doShareFiles(String title, String text, String paths, String mime) {
        String authority = getPackageName() + FyneShareProvider.AUTHORITY_SUFFIX;
        if (getPackageManager().resolveContentProvider(authority, 0) == null) {
            return false;
        }

        ArrayList<Uri> uris = new ArrayList<Uri>();
        for (String path : paths.split("\n")) {
            if (path.isEmpty()) {
                continue;
            }
            uris.add(new Uri.Builder().scheme("content").authority(authority).path(path).build());
        }
        if (uris.isEmpty()) {
            return false;
        }

        Intent intent;
        if (uris.size() == 1) {
            intent = new Intent(Intent.ACTION_SEND);
            intent.putExtra(Intent.EXTRA_STREAM, uris.get(0));
        } else {
            intent = new Intent(Intent.ACTION_SEND_MULTIPLE);
            intent.putParcelableArrayListExtra(Intent.EXTRA_STREAM, uris);
        }
        intent.setType(mime);
        if (text != null && !text.isEmpty()) {
            intent.putExtra(Intent.EXTRA_TEXT, text);
        }
        if (title != null && !title.isEmpty()) {
            intent.putExtra(Intent.EXTRA_SUBJECT, title);
            intent.putExtra(Intent.EXTRA_TITLE, title);
        }

        // the clip data carries the read permission through the chooser to the app that is picked
        ClipData clip = ClipData.newRawUri(null, uris.get(0));
        for (int i = 1; i < uris.size(); i++) {
            clip.addItem(new ClipData.Item(uris.get(i)));
        }
        intent.setClipData(clip);
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);

        try {
            startActivity(Intent.createChooser(intent, null));
        } catch (Exception e) {
            Log.e("Fyne", "Unable to share files", e);
            return false;
        }
        return true;
    }

    // -------------------------------------------------------------------------
    // Scheduled notifications via AlarmManager.
    //
    // For delivery to survive the app process being killed, the FyneNotificationReceiver
    // inner class must be declared in AndroidManifest.xml:
    //
    //   <receiver android:name="org.golang.app.FyneNotificationReceiver"
    //             android:exported="false" />
    //
    // The packaging tool is responsible for emitting that line. If the receiver is not
    // registered the schedule call returns false and the Go layer falls back to an
    // in-process scheduler. Cancellation always uses the same identifier so the same
    // PendingIntent can be reproduced and removed from AlarmManager.
    // -------------------------------------------------------------------------

    static boolean scheduleNotification(String id, String title, String body, boolean silent, long deliveryTimeMillis) {
        if (goNativeActivity == null) {
            return false;
        }
        return goNativeActivity.doScheduleNotification(id, title, body, silent, deliveryTimeMillis);
    }

    boolean doScheduleNotification(String id, String title, String body, boolean silent, long deliveryTimeMillis) {
        // If the receiver is not registered in the manifest the scheduled alarm
        // will fire into the void once the app is killed; report failure so the
        // Go layer can fall back to in-process scheduling instead.
        ComponentName receiver = new ComponentName(this, FyneNotificationReceiver.class);
        try {
            getPackageManager().getReceiverInfo(receiver, 0);
        } catch (PackageManager.NameNotFoundException e) {
            return false;
        }

        AlarmManager alarmMgr = (AlarmManager) getSystemService(Context.ALARM_SERVICE);
        if (alarmMgr == null) {
            return false;
        }

        Intent intent = new Intent(this, FyneNotificationReceiver.class);
        intent.putExtra("title", title);
        intent.putExtra("body", body);
        intent.putExtra("silent", silent);
        intent.putExtra("notif_id", id.hashCode());

        int flags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            flags |= PendingIntent.FLAG_IMMUTABLE;
        }

        PendingIntent pi = PendingIntent.getBroadcast(this, id.hashCode(), intent, flags);
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                alarmMgr.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, deliveryTimeMillis, pi);
            } else {
                alarmMgr.set(AlarmManager.RTC_WAKEUP, deliveryTimeMillis, pi);
            }
        } catch (SecurityException e) {
            Log.e("Fyne", "AlarmManager rejected scheduled notification", e);
            return false;
        }
        return true;
    }

    static void cancelScheduledNotification(String id) {
        if (goNativeActivity == null) {
            return;
        }
        goNativeActivity.doCancelScheduledNotification(id);
    }

    void doCancelScheduledNotification(String id) {
        AlarmManager alarmMgr = (AlarmManager) getSystemService(Context.ALARM_SERVICE);
        if (alarmMgr == null) {
            return;
        }

        Intent intent = new Intent(this, FyneNotificationReceiver.class);
        int flags = PendingIntent.FLAG_NO_CREATE;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            flags |= PendingIntent.FLAG_IMMUTABLE;
        }

        PendingIntent pi = PendingIntent.getBroadcast(this, id.hashCode(), intent, flags);
        if (pi != null) {
            alarmMgr.cancel(pi);
            pi.cancel();
        }

        // Also drop any already-posted notification with the same id so cancelling
        // after delivery clears it from the shade.
        NotificationManager mgr = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
        if (mgr != null) {
            mgr.cancel(id.hashCode());
        }
    }

	static int getRune(int deviceId, int keyCode, int metaState) {
		try {
			int rune = KeyCharacterMap.load(deviceId).get(keyCode, metaState);
			if (rune == 0) {
				return -1;
			}
			return rune;
		} catch (KeyCharacterMap.UnavailableException e) {
			return -1;
		} catch (Exception e) {
			Log.e("Fyne", "exception reading KeyCharacterMap", e);
			return -1;
		}
	}

	private void load() {
		// Interestingly, NativeActivity uses a different method
		// to find native code to execute, avoiding
		// System.loadLibrary. The result is Java methods
		// implemented in C with JNIEXPORT (and JNI_OnLoad) are not
		// available unless an explicit call to System.loadLibrary
		// is done. So we do it here, borrowing the name of the
		// library from the same AndroidManifest.xml metadata used
		// by NativeActivity.
		try {
			ActivityInfo ai = getPackageManager().getActivityInfo(
					getIntent().getComponent(), PackageManager.GET_META_DATA);
			if (ai.metaData == null) {
				Log.e("Fyne", "loadLibrary: no manifest metadata found");
				return;
			}
			String libName = ai.metaData.getString("android.app.lib_name");
			System.loadLibrary(libName);
		} catch (Exception e) {
			Log.e("Fyne", "loadLibrary failed", e);
		}
	}

	@Override
	public void onCreate(Bundle savedInstanceState) {
		load();
		super.onCreate(savedInstanceState);
		setupEntry();
		updateTheme(getResources().getConfiguration());

		View view = findViewById(android.R.id.content).getRootView();
		view.addOnLayoutChangeListener(new View.OnLayoutChangeListener() {
			public void onLayoutChange (View v, int left, int top, int right, int bottom,
			                            int oldLeft, int oldTop, int oldRight, int oldBottom) {
				GoNativeActivity.this.updateLayout();
			}
		});
    }

    private void setupEntry() {
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                mTextEdit = new EditText(goNativeActivity);
                mTextEdit.setVisibility(View.GONE);
                mTextEdit.setInputType(DEFAULT_INPUT_TYPE);

                FrameLayout.LayoutParams mEditTextLayoutParams = new FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.WRAP_CONTENT, FrameLayout.LayoutParams.WRAP_CONTENT);
                mTextEdit.setLayoutParams(mEditTextLayoutParams);
                addContentView(mTextEdit, mEditTextLayoutParams);

                // always place one character so all keyboards can send backspace
                mTextEdit.setText(" ");
                mTextEdit.setSelection(mTextEdit.getText().length());

                mTextEdit.addTextChangedListener(mTextWatcher);
            }
        });
	}

	@Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        // unhandled request
        if (requestCode != FILE_OPEN_CODE && requestCode != FILE_SAVE_CODE) {
            return;
        }

        // dialog was cancelled
        if (resultCode != Activity.RESULT_OK) {
            filePickerReturned("");
            return;
        }

        Uri uri = data.getData();
        final int takeFlags = data.getFlags() & Intent.FLAG_GRANT_READ_URI_PERMISSION;
        getContentResolver().takePersistableUriPermission(uri, takeFlags);
        filePickerReturned(uri.toString());
    }

    @Override
    public void onBackPressed() {
        if (goNativeActivity.keyboardUp) {
            hideKeyboard();
            return;
        }

        // skip the default behaviour - we can call finishActivity if we want to go back
        backPressed();
    }

    public void finishActivity() {
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                GoNativeActivity.super.onBackPressed();
            }
        });
    }

    @Override
    public void onConfigurationChanged(Configuration config) {
        super.onConfigurationChanged(config);
        updateTheme(config);
    }

    protected void updateTheme(Configuration config) {
        boolean dark = (config.uiMode & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
        setDarkMode(dark);
        updateSystemBarsAppearance(dark);
    }

    private void updateSystemBarsAppearance(boolean dark) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            WindowInsetsController controller = getWindow().getInsetsController();
            if (controller != null) {
                int lightFlags = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS |
                        WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                controller.setSystemBarsAppearance(dark ? 0 : lightFlags, lightFlags);
            }
        } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            View decorView = getWindow().getDecorView();
            int flags = decorView.getSystemUiVisibility();
            if (dark) {
                flags &= ~View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    flags &= ~View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
                }
            } else {
                flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    flags |= View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
                }
            }
            decorView.setSystemUiVisibility(flags);
        }
    }

    // -------------------------------------------------------------------------
    // Android accessibility bridge  (real-view overlay approach)
    // -------------------------------------------------------------------------

    static final int ROLE_BUTTON    = 1;
    static final int ROLE_TEXT      = 2;
    static final int ROLE_LINK      = 3;
    static final int ROLE_CONTAINER = 4;

    // Called once from Go (via JNI).
    static void setupAccessibility() {
        goNativeActivity.doSetupAccessibility();
    }

    void doSetupAccessibility() {
        runOnUiThread(new Runnable() {
            @Override
            public void run() {
                if (mA11yContainer != null) {
                    return; // already set up
                }
                // Full-screen transparent container.  Its children are the real
                // accessibility Views; they intercept no touch events.
                mA11yContainer = new FrameLayout(goNativeActivity);
                mA11yContainer.setClickable(false);
                mA11yContainer.setFocusable(false);

                mA11yContainer.setImportantForAccessibility(
                        View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);

                ViewGroup decorView = (ViewGroup) getWindow().getDecorView();
                decorView.addView(mA11yContainer, new FrameLayout.LayoutParams(
                        FrameLayout.LayoutParams.MATCH_PARENT,
                        FrameLayout.LayoutParams.MATCH_PARENT));

                // If Go already committed nodes before the UI thread ran, apply them now.
                applySnapshot();
            }
        });
    }

    // Called from Go (via JNI) before rebuilding the accessibility tree.
    static synchronized void clearAccessibilityNodes() {
        sStagingData.clear();
        sStagingLabels.clear();
    }

    // Called from Go (via JNI) to register one accessible element.
    static synchronized void addAccessibilityNode(int id, int role, String label,
            int x, int y, int width, int height, int parentID) {
        sStagingData.add(new int[]{id, role, x, y, width, height});
        sStagingLabels.add(label != null ? label : "");
    }

    // Called from Go (via JNI) after all nodes for this frame have been added.
    static synchronized void commitAccessibilityNodes() {
        // Build a cheap signature to avoid redundant UI work.
        StringBuilder sig = new StringBuilder();
        for (int i = 0; i < sStagingData.size(); i++) {
            int[] d = sStagingData.get(i);
            sig.append(d[0]).append(',').append(d[1]).append(',')
               .append(d[2]).append(',').append(d[3]).append(',')
               .append(d[4]).append(',').append(d[5]).append(';')
               .append(sStagingLabels.get(i)).append('|');
        }
        String newSig = sig.toString();
        boolean changed = !newSig.equals(sLastCommittedSignature);
        sLastCommittedSignature = newSig;

        if (!changed) {
            return;
        }

        // Snapshot the staging data for the UI thread (sStagingData is modified
        // on Go threads so we must not access it directly from the UI thread).
        final List<int[]>  snapData   = new ArrayList<>(sStagingData);
        final List<String> snapLabels = new ArrayList<>(sStagingLabels);

        if (mA11yContainer == null) {
            return; // UI not ready yet; doSetupAccessibility will call applySnapshot.
        }
        mA11yContainer.post(new Runnable() {
            @Override
            public void run() {
                rebuildA11yViews(snapData, snapLabels);
            }
        });
    }

    // Applies the most-recently committed snapshot.  Called on the UI thread
    // either from doSetupAccessibility (if setup ran after commit) or from the
    // post() in commitAccessibilityNodes.
    private static void applySnapshot() {
        // Take a consistent copy of the current staging data.
        final List<int[]>  snapData;
        final List<String> snapLabels;
        synchronized (GoNativeActivity.class) {
            snapData   = new ArrayList<>(sStagingData);
            snapLabels = new ArrayList<>(sStagingLabels);
        }
        rebuildA11yViews(snapData, snapLabels);
    }

    // Must be called on the UI thread.
    private static void rebuildA11yViews(List<int[]> data, List<String> labels) {
        if (mA11yContainer == null) {
            return;
        }
        mA11yContainer.removeAllViews();

        for (int i = 0; i < data.size(); i++) {
            final int[] d     = data.get(i);
            final String label = labels.get(i);
            final int role  = d[1];
            final int x = d[2], y = d[3], w = d[4], h = d[5];

            View v = new View(goNativeActivity);
            // Non-interactive so touch events fall through to the GL surface.
            // No background is set, so the view is visually transparent.
            // setAlpha is deliberately NOT called: alpha=0 causes TalkBack to
            // mark the view as not visible to the user and skip it.
            v.setClickable(false);
            v.setFocusable(false);
            v.setContentDescription(label);
            v.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_YES);

            // Customise the AccessibilityNodeInfo so TalkBack announces the
            // correct role (Button vs label) and actions.
            final int roleCopy = role;
            final String labelCopy = label;
            v.setAccessibilityDelegate(new View.AccessibilityDelegate() {
                @Override
                public void onInitializeAccessibilityNodeInfo(
                        View host, AccessibilityNodeInfo info) {
                    super.onInitializeAccessibilityNodeInfo(host, info);
                    info.setContentDescription(labelCopy);
                    switch (roleCopy) {
                        case ROLE_BUTTON:
                        case ROLE_LINK:
                            info.setClassName("android.widget.Button");
                            info.setClickable(true);
                            info.addAction(AccessibilityNodeInfo.ACTION_CLICK);
                            break;
                        default: // ROLE_TEXT
                            info.setClassName("android.widget.TextView");
                            info.setText(labelCopy);
                            break;
                    }
                }
            });

            // Position the view at the widget's screen-pixel coordinates.
            FrameLayout.LayoutParams lp = new FrameLayout.LayoutParams(w, h);
            lp.leftMargin = x;
            lp.topMargin  = y;
            mA11yContainer.addView(v, lp);
        }
    }

    private static final String SECRET_KEY_ALIAS = "fyne-secret-preferences";
    private static final int SECRET_GCM_TAG_BITS = 128;

    static byte[] secretEncrypt(byte[] data) {
        try {
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.ENCRYPT_MODE, secretKey());
            byte[] iv = cipher.getIV();
            byte[] encrypted = cipher.doFinal(data);

            byte[] out = new byte[1 + iv.length + encrypted.length];
            out[0] = (byte) iv.length;
            System.arraycopy(iv, 0, out, 1, iv.length);
            System.arraycopy(encrypted, 0, out, 1 + iv.length, encrypted.length);
            return out;
        } catch (Exception e) {
            Log.e("Fyne", "Failed to encrypt secret preferences", e);
            return null;
        }
    }

    static byte[] secretDecrypt(byte[] data) {
        try {
            if (data == null || data.length < 1) {
                return null;
            }
            int ivLen = data[0] & 0xff;
            if (data.length < 1 + ivLen) {
                return null;
            }
            byte[] iv = new byte[ivLen];
            System.arraycopy(data, 1, iv, 0, ivLen);

            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.DECRYPT_MODE, secretKey(), new GCMParameterSpec(SECRET_GCM_TAG_BITS, iv));
            return cipher.doFinal(data, 1 + ivLen, data.length - 1 - ivLen);
        } catch (Exception e) {
            Log.e("Fyne", "Failed to decrypt secret preferences", e);
            return null;
        }
    }

    private static SecretKey secretKey() throws Exception {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.M) {
            throw new UnsupportedOperationException("Android Keystore requires API 23");
        }

        KeyStore keyStore = KeyStore.getInstance("AndroidKeyStore");
        keyStore.load(null);
        KeyStore.Entry entry = keyStore.getEntry(SECRET_KEY_ALIAS, null);
        if (entry instanceof KeyStore.SecretKeyEntry) {
            return ((KeyStore.SecretKeyEntry) entry).getSecretKey();
        }

        KeyGenerator generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        generator.init(new KeyGenParameterSpec.Builder(SECRET_KEY_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build());
        return generator.generateKey();
    }
}
