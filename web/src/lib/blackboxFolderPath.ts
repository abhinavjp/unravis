/**
 * The folder a Windows file path sits in. The server opens the parent folder of a file (open_folder.go), so the
 * result says that folder, not the file. A path that is not a .json file is returned as it is.
 */
export function folderOfFile(path: string): string {
  if (!/\.json$/i.test(path)) return path;
  const i = path.lastIndexOf('\\');
  // Keep the drive root with its slash (C:\), as the server does.
  return i < 0 ? path : i < 3 ? path.slice(0, 3) : path.slice(0, i);
}
