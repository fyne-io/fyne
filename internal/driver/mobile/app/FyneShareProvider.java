package org.golang.app;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import android.webkit.MimeTypeMap;
import java.io.File;
import java.io.FileNotFoundException;
import java.io.IOException;

// FyneShareProvider gives other apps read access to the files that this app has chosen
// to share. Android does not allow file paths to be passed between apps, so the files
// are copied to the "fyne-share" folder of the app cache and offered as content URIs
// that this provider serves. Access is granted for each share, to the app that the user
// picks, the provider is never exported.
//
// It must be declared in the application's AndroidManifest.xml, with the package name
// of the app in place of PACKAGE:
//
//   <provider android:name="org.golang.app.FyneShareProvider"
//             android:authorities="PACKAGE.fyneshare"
//             android:exported="false"
//             android:grantUriPermissions="true" />
//
// The Fyne packaging tool is responsible for emitting that element. If the provider is
// not registered then sharing files reports failure and Fyne shows its own share dialog.
public class FyneShareProvider extends ContentProvider {
    static final String AUTHORITY_SUFFIX = ".fyneshare";
    static final String FOLDER = "fyne-share";

    @Override
    public boolean onCreate() {
        return true;
    }

    private File fileForUri(Uri uri) throws FileNotFoundException {
        String path = uri.getPath();
        if (path == null) {
            throw new FileNotFoundException("No path in " + uri);
        }

        try {
            File root = new File(getContext().getCacheDir(), FOLDER).getCanonicalFile();
            File file = new File(root, path).getCanonicalFile();
            // do not allow a path to refer to anything outside of the share folder
            if (!file.getPath().startsWith(root.getPath() + File.separator) || !file.isFile()) {
                throw new FileNotFoundException("No shared file for " + uri);
            }
            return file;
        } catch (IOException e) {
            throw new FileNotFoundException("No shared file for " + uri);
        }
    }

    @Override
    public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        if (!"r".equals(mode)) {
            throw new FileNotFoundException("Shared files are read only");
        }
        return ParcelFileDescriptor.open(fileForUri(uri), ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override
    public String getType(Uri uri) {
        String name = uri.getLastPathSegment();
        if (name != null) {
            int dot = name.lastIndexOf('.');
            if (dot >= 0) {
                String type = MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substring(dot + 1).toLowerCase());
                if (type != null) {
                    return type;
                }
            }
        }
        return "application/octet-stream";
    }

    @Override
    public Cursor query(Uri uri, String[] projection, String selection, String[] selectionArgs, String sortOrder) {
        File file;
        try {
            file = fileForUri(uri);
        } catch (FileNotFoundException e) {
            return null;
        }

        if (projection == null) {
            projection = new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
        }
        Object[] values = new Object[projection.length];
        for (int i = 0; i < projection.length; i++) {
            if (OpenableColumns.DISPLAY_NAME.equals(projection[i])) {
                values[i] = file.getName();
            } else if (OpenableColumns.SIZE.equals(projection[i])) {
                values[i] = file.length();
            }
        }

        MatrixCursor cursor = new MatrixCursor(projection, 1);
        cursor.addRow(values);
        return cursor;
    }

    @Override
    public Uri insert(Uri uri, ContentValues values) {
        throw new UnsupportedOperationException("Shared files are read only");
    }

    @Override
    public int update(Uri uri, ContentValues values, String selection, String[] selectionArgs) {
        throw new UnsupportedOperationException("Shared files are read only");
    }

    @Override
    public int delete(Uri uri, String selection, String[] selectionArgs) {
        throw new UnsupportedOperationException("Shared files are read only");
    }
}
