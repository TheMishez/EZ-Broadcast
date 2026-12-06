// Replaces an .exe's main icon in place (used by scripts/brand.ps1 on obs64.exe).
//
// OBS keeps its icon as a NAMED group ("IDI_ICON1"). Tools like rcedit add a
// second, numbered group instead of replacing it, and Windows (Explorer, Task
// Manager, the taskbar) uses named groups first, so the old icon still shows.
// This writes the new images as fresh RT_ICON entries and points the existing
// group, under its existing name and language, at them. Qt also loads
// "IDI_ICON1" for its window classes, so it gets the new icon too.
using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.IO;
using System.Runtime.InteropServices;

// Every resource API is declared CharSet.Unicode: the default binds the ANSI (...A)
// variants, which hand back resource names as 8-bit strings.
public static class IconPatch
{
    const uint LOAD_LIBRARY_AS_DATAFILE = 0x2, LOAD_LIBRARY_AS_IMAGE_RESOURCE = 0x20;
    static readonly IntPtr RT_ICON = (IntPtr)3, RT_GROUP_ICON = (IntPtr)14;

    [DllImport("kernel32", SetLastError = true, CharSet = CharSet.Unicode)]
    static extern IntPtr LoadLibraryEx(string file, IntPtr reserved, uint flags);
    [DllImport("kernel32")] static extern bool FreeLibrary(IntPtr h);
    [DllImport("kernel32", SetLastError = true, CharSet = CharSet.Unicode)]
    static extern IntPtr BeginUpdateResource(string file, bool deleteExisting);
    [DllImport("kernel32", SetLastError = true, CharSet = CharSet.Unicode)]
    static extern bool UpdateResource(IntPtr h, IntPtr type, IntPtr name, ushort lang, byte[] data, uint size);
    [DllImport("kernel32", SetLastError = true)]
    static extern bool EndUpdateResource(IntPtr h, bool discard);
    [DllImport("kernel32", SetLastError = true, CharSet = CharSet.Unicode)]
    static extern IntPtr FindResourceEx(IntPtr h, IntPtr type, IntPtr name, ushort lang);
    [DllImport("kernel32")] static extern IntPtr LoadResource(IntPtr h, IntPtr res);
    [DllImport("kernel32")] static extern IntPtr LockResource(IntPtr res);
    [DllImport("kernel32")] static extern uint SizeofResource(IntPtr h, IntPtr res);

    delegate bool EnumNameProc(IntPtr h, IntPtr type, IntPtr name, IntPtr param);
    delegate bool EnumLangProc(IntPtr h, IntPtr type, IntPtr name, ushort lang, IntPtr param);
    [DllImport("kernel32", CharSet = CharSet.Unicode)] static extern bool EnumResourceNames(IntPtr h, IntPtr type, EnumNameProc cb, IntPtr param);
    [DllImport("kernel32", CharSet = CharSet.Unicode)] static extern bool EnumResourceLanguages(IntPtr h, IntPtr type, IntPtr name, EnumLangProc cb, IntPtr param);

    static bool IsIntResource(IntPtr p) { return ((ulong)p.ToInt64() >> 16) == 0; }

    // A group name as UpdateResource wants it: an ID, or a string we keep alive.
    class ResName : IDisposable
    {
        public readonly IntPtr Ptr; readonly bool owned;
        public readonly string Text;
        public ResName(IntPtr enumName)
        {
            if (IsIntResource(enumName)) { Ptr = enumName; Text = "#" + enumName.ToInt64(); }
            else { Text = Marshal.PtrToStringUni(enumName); Ptr = Marshal.StringToHGlobalUni(Text); owned = true; }
        }
        public void Dispose() { if (owned) Marshal.FreeHGlobal(Ptr); }
    }

    class Scan
    {
        public List<string> GroupNames = new List<string>();
        public Dictionary<string, List<ushort>> GroupLangs = new Dictionary<string, List<ushort>>();
        public int MaxIconId;
    }

    static Scan Read(string exe)
    {
        var s = new Scan();
        IntPtr h = LoadLibraryEx(exe, IntPtr.Zero, LOAD_LIBRARY_AS_DATAFILE | LOAD_LIBRARY_AS_IMAGE_RESOURCE);
        if (h == IntPtr.Zero) throw new Win32Exception(Marshal.GetLastWin32Error(), "LoadLibraryEx " + exe);
        try
        {
            EnumResourceNames(h, RT_ICON, (m, t, n, p) =>
            {
                if (IsIntResource(n)) s.MaxIconId = Math.Max(s.MaxIconId, (int)n.ToInt64());
                return true;
            }, IntPtr.Zero);
            EnumResourceNames(h, RT_GROUP_ICON, (m, t, n, p) =>
            {
                var rn = new ResName(n);
                var langs = new List<ushort>();
                EnumResourceLanguages(m, t, n, (m2, t2, n2, lang, p2) => { langs.Add(lang); return true; }, IntPtr.Zero);
                s.GroupNames.Add(rn.Text);
                s.GroupLangs[rn.Text] = langs;
                rn.Dispose();
                return true;
            }, IntPtr.Zero);
        }
        finally { FreeLibrary(h); }
        return s;
    }

    static IntPtr NamePtr(string text, List<IntPtr> toFree)
    {
        if (text.StartsWith("#")) return (IntPtr)long.Parse(text.Substring(1));
        IntPtr p = Marshal.StringToHGlobalUni(text);
        toFree.Add(p);
        return p;
    }

    /// <summary>Points the exe's first icon group at the images in icoPath. Returns a short report.</summary>
    public static string Replace(string exe, string icoPath)
    {
        byte[] ico = File.ReadAllBytes(icoPath);
        if (BitConverter.ToUInt16(ico, 0) != 0 || BitConverter.ToUInt16(ico, 2) != 1)
            throw new InvalidDataException(icoPath + " is not an .ico file");
        int count = BitConverter.ToUInt16(ico, 4);

        Scan before = Read(exe);
        if (before.GroupNames.Count == 0) throw new InvalidOperationException("no icon group in " + exe);
        // Explorer uses the first group in resource order (named before numbered); that's OBS's.
        string main = before.GroupNames[0];
        var langs = before.GroupLangs[main];
        if (langs.Count == 0) langs.Add(1033);

        var toFree = new List<IntPtr>();
        IntPtr hu = BeginUpdateResource(exe, false);
        if (hu == IntPtr.Zero) throw new Win32Exception(Marshal.GetLastWin32Error(), "BeginUpdateResource");
        bool ok = false;
        try
        {
            int firstId = before.MaxIconId + 1;
            var group = new MemoryStream();
            var w = new BinaryWriter(group);
            w.Write((ushort)0); w.Write((ushort)1); w.Write((ushort)count);
            for (int i = 0; i < count; i++)
            {
                int e = 6 + 16 * i;
                uint size = BitConverter.ToUInt32(ico, e + 8), offset = BitConverter.ToUInt32(ico, e + 12);
                byte[] img = new byte[size];
                Array.Copy(ico, offset, img, 0, size);
                ushort id = (ushort)(firstId + i);
                if (!UpdateResource(hu, RT_ICON, (IntPtr)id, langs[0], img, size))
                    throw new Win32Exception(Marshal.GetLastWin32Error(), "UpdateResource RT_ICON");
                w.Write(ico, e, 12);   // width, height, colors, reserved, planes, bitcount, bytes
                w.Write(id);           // GRPICONDIRENTRY ends in the RT_ICON id instead of a file offset
            }
            byte[] g = group.ToArray();
            foreach (ushort lang in langs)
                if (!UpdateResource(hu, RT_GROUP_ICON, NamePtr(main, toFree), lang, g, (uint)g.Length))
                    throw new Win32Exception(Marshal.GetLastWin32Error(), "UpdateResource RT_GROUP_ICON");
            // Groups other tools added (e.g. rcedit's #1) would just be clutter: remove them.
            foreach (string other in before.GroupNames)
            {
                if (other == main) continue;
                foreach (ushort lang in before.GroupLangs[other])
                    UpdateResource(hu, RT_GROUP_ICON, NamePtr(other, toFree), lang, null, 0);
            }
            ok = true;
        }
        finally
        {
            if (!EndUpdateResource(hu, !ok) && ok)
                throw new Win32Exception(Marshal.GetLastWin32Error(), "EndUpdateResource");
            foreach (var p in toFree) Marshal.FreeHGlobal(p);
        }

        // Verify: one group left, it's the original name, and it lists our images.
        Scan after = Read(exe);
        if (after.GroupNames.Count != 1 || after.GroupNames[0] != main)
            throw new InvalidOperationException("icon groups after patch: " + string.Join(", ", after.GroupNames));
        IntPtr h = LoadLibraryEx(exe, IntPtr.Zero, LOAD_LIBRARY_AS_DATAFILE | LOAD_LIBRARY_AS_IMAGE_RESOURCE);
        try
        {
            var tmp = new List<IntPtr>();
            IntPtr res = FindResourceEx(h, RT_GROUP_ICON, NamePtr(main, tmp), langs[0]);
            foreach (var p in tmp) Marshal.FreeHGlobal(p);
            if (res == IntPtr.Zero) throw new InvalidOperationException("patched icon group not found");
            IntPtr data = LockResource(LoadResource(h, res));
            int n = Marshal.ReadInt16(data, 4);
            if (n != count) throw new InvalidOperationException("patched icon group has " + n + " images, expected " + count);
        }
        finally { FreeLibrary(h); }
        return string.Format("{0}: {1} images (lang {2}), replaced the old ones", main, count, string.Join("/", langs));
    }
}
