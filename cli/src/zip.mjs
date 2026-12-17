import fs from 'node:fs/promises';
import path from 'node:path';
import zlib from 'node:zlib';

const IGNORED_NAMES = new Set(['.git', 'node_modules', '.DS_Store', 'Thumbs.db']);

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let k = 0; k < 8; k++) {
      c = (c & 1) !== 0 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    }
    table[i] = c >>> 0;
  }
  return table;
})();

export function crc32(buf) {
  let crc = 0xffffffff;
  for (let i = 0; i < buf.length; i++) {
    crc = CRC_TABLE[(crc ^ buf[i]) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

async function collectFiles(rootDir, currentDir = rootDir, acc = []) {
  const entries = await fs.readdir(currentDir, { withFileTypes: true });
  entries.sort((a, b) => a.name.localeCompare(b.name));
  for (const entry of entries) {
    if (IGNORED_NAMES.has(entry.name)) continue;
    const full = path.join(currentDir, entry.name);
    if (entry.isDirectory()) {
      await collectFiles(rootDir, full, acc);
    } else if (entry.isFile()) {
      const rel = path.relative(rootDir, full).split(path.sep).join('/');
      acc.push({ full, rel });
    }
  }
  return acc;
}

/**
 * Packs a directory into a standard Deflate ZIP buffer compatible with Go archive/zip.
 */
export async function zipDirectory(dirPath) {
  const files = await collectFiles(dirPath);
  if (files.length === 0) {
    throw new Error(`Directory is empty: ${dirPath}`);
  }

  const localParts = [];
  const centralParts = [];
  let offset = 0;

  for (const file of files) {
    const raw = await fs.readFile(file.full);
    const compressed = zlib.deflateRawSync(raw);
    const nameBuf = Buffer.from(file.rel, 'utf8');
    const crc = crc32(raw);

    // Local file header (30 bytes + filename)
    const lfh = Buffer.alloc(30);
    lfh.writeUInt32LE(0x04034b50, 0);
    lfh.writeUInt16LE(20, 4); // version needed: 2.0
    lfh.writeUInt16LE(0x0800, 6); // UTF-8 filename flag
    lfh.writeUInt16LE(8, 8); // compression: Deflate
    lfh.writeUInt16LE(0, 10);
    lfh.writeUInt16LE(0x5421, 12);
    lfh.writeUInt32LE(crc, 14);
    lfh.writeUInt32LE(compressed.length, 18);
    lfh.writeUInt32LE(raw.length, 22);
    lfh.writeUInt16LE(nameBuf.length, 26);
    lfh.writeUInt16LE(0, 28);

    localParts.push(lfh, nameBuf, compressed);

    // Central directory header (46 bytes + filename)
    const cdh = Buffer.alloc(46);
    cdh.writeUInt32LE(0x02014b50, 0);
    cdh.writeUInt16LE(20, 4);
    cdh.writeUInt16LE(20, 6);
    cdh.writeUInt16LE(0x0800, 8);
    cdh.writeUInt16LE(8, 10);
    cdh.writeUInt16LE(0, 12);
    cdh.writeUInt16LE(0x5421, 14);
    cdh.writeUInt32LE(crc, 16);
    cdh.writeUInt32LE(compressed.length, 20);
    cdh.writeUInt32LE(raw.length, 24);
    cdh.writeUInt16LE(nameBuf.length, 28);
    cdh.writeUInt16LE(0, 30);
    cdh.writeUInt16LE(0, 32);
    cdh.writeUInt16LE(0, 34);
    cdh.writeUInt16LE(0, 36);
    cdh.writeUInt32LE(0, 38);
    cdh.writeUInt32LE(offset, 42);

    centralParts.push(cdh, nameBuf);
    offset += lfh.length + nameBuf.length + compressed.length;
  }

  const centralDir = Buffer.concat(centralParts);
  const eocd = Buffer.alloc(22);
  eocd.writeUInt32LE(0x06054b50, 0);
  eocd.writeUInt16LE(0, 4);
  eocd.writeUInt16LE(0, 6);
  eocd.writeUInt16LE(files.length, 8);
  eocd.writeUInt16LE(files.length, 10);
  eocd.writeUInt32LE(centralDir.length, 12);
  eocd.writeUInt32LE(offset, 16);
  eocd.writeUInt16LE(0, 20);

  return Buffer.concat([...localParts, centralDir, eocd]);
}

const MAX_UNPACK_BYTES = 50 * 1024 * 1024;

function sanitizeZipEntryPath(raw) {
  if (typeof raw !== 'string' || raw.includes('\0')) {
    throw new Error(`Invalid ZIP entry path: ${raw}`);
  }
  const norm = raw.replaceAll('\\', '/');
  if (norm.startsWith('/') || /^[A-Za-z]:/.test(norm)) {
    throw new Error(`Absolute path not allowed in ZIP: ${raw}`);
  }
  const parts = norm.split('/').filter((s) => s !== '' && s !== '.');
  if (parts.length === 0 || parts.some((s) => s === '..')) {
    throw new Error(`Unsafe traversal path in ZIP: ${raw}`);
  }
  return parts.join('/');
}

/**
 * Extracts entries from a standard Store (0) / Deflate (8) ZIP Buffer without external dependencies.
 * Reads sizes, CRC, and method strictly from the Central Directory so data-descriptor archives (e.g. Go archive/zip) work reliably.
 */
export function unzipBuffer(buf) {
  if (!Buffer.isBuffer(buf) || buf.length < 22) {
    throw new Error('Invalid ZIP buffer: archive too short');
  }

  const minOffset = Math.max(0, buf.length - 22 - 65535);
  let eocdOffset = -1;
  for (let i = buf.length - 22; i >= minOffset; i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) {
      const commentLen = buf.readUInt16LE(i + 20);
      if (i + 22 + commentLen === buf.length) {
        eocdOffset = i;
        break;
      }
    }
  }
  if (eocdOffset === -1) {
    throw new Error('Invalid ZIP archive: End of Central Directory not found');
  }

  const diskNum = buf.readUInt16LE(eocdOffset + 4);
  const cdDisk = buf.readUInt16LE(eocdOffset + 6);
  const entriesOnDisk = buf.readUInt16LE(eocdOffset + 8);
  const totalEntries = buf.readUInt16LE(eocdOffset + 10);
  const cdSize = buf.readUInt32LE(eocdOffset + 12);
  const cdOffset = buf.readUInt32LE(eocdOffset + 16);

  if (
    diskNum !== 0 ||
    cdDisk !== 0 ||
    entriesOnDisk !== totalEntries ||
    totalEntries === 0xffff ||
    cdOffset === 0xffffffff ||
    cdSize === 0xffffffff
  ) {
    throw new Error('Unsupported multi-disk or ZIP64 archive');
  }
  if (cdOffset + cdSize > eocdOffset) {
    throw new Error('Invalid ZIP archive: Central Directory out of bounds');
  }

  const out = [];
  let pos = cdOffset;
  let totalUnpacked = 0;

  for (let idx = 0; idx < totalEntries; idx++) {
    if (pos + 46 > cdOffset + cdSize || buf.readUInt32LE(pos) !== 0x02014b50) {
      throw new Error('Invalid ZIP archive: corrupt Central Directory entry');
    }

    const gpFlag = buf.readUInt16LE(pos + 8);
    const method = buf.readUInt16LE(pos + 10);
    const expectedCrc = buf.readUInt32LE(pos + 16);
    const compressedSize = buf.readUInt32LE(pos + 20);
    const uncompressedSize = buf.readUInt32LE(pos + 24);
    const nameLen = buf.readUInt16LE(pos + 28);
    const extraLen = buf.readUInt16LE(pos + 30);
    const commentLen = buf.readUInt16LE(pos + 32);
    const extAttr = buf.readUInt32LE(pos + 38);
    const lfhOffset = buf.readUInt32LE(pos + 42);

    const headerEnd = pos + 46 + nameLen + extraLen + commentLen;
    if (headerEnd > cdOffset + cdSize) {
      throw new Error('Invalid ZIP archive: entry header exceeds Central Directory');
    }

    const rawName = buf.subarray(pos + 46, pos + 46 + nameLen).toString('utf8');
    pos = headerEnd;

    // Skip explicit directory entries.
    if (rawName.endsWith('/')) {
      continue;
    }

    // Reject POSIX symlinks encoded in external file attributes.
    const posixMode = (extAttr >>> 16) & 0xf000;
    if (posixMode === 0xa000) {
      throw new Error(`Symlinks are not allowed in ZIP: ${rawName}`);
    }
    if ((gpFlag & 0x0001) !== 0) {
      throw new Error(`Encrypted ZIP entries are not supported: ${rawName}`);
    }

    const relPath = sanitizeZipEntryPath(rawName);
    if (lfhOffset + 30 > cdOffset || buf.readUInt32LE(lfhOffset) !== 0x04034b50) {
      throw new Error(`Invalid Local File Header for ${relPath}`);
    }
    const lfhNameLen = buf.readUInt16LE(lfhOffset + 26);
    const lfhExtraLen = buf.readUInt16LE(lfhOffset + 28);
    const dataStart = lfhOffset + 30 + lfhNameLen + lfhExtraLen;
    const dataEnd = dataStart + compressedSize;
    if (dataStart < lfhOffset + 30 || dataEnd > cdOffset) {
      throw new Error(`ZIP entry data out of bounds for ${relPath}`);
    }

    const compressed = buf.subarray(dataStart, dataEnd);
    let raw;
    if (method === 0) {
      raw = Buffer.from(compressed);
    } else if (method === 8) {
      raw = zlib.inflateRawSync(compressed);
    } else {
      throw new Error(`Unsupported ZIP compression method ${method} for ${relPath}`);
    }

    if (raw.length !== uncompressedSize) {
      throw new Error(`ZIP size mismatch for ${relPath}: got ${raw.length}, expected ${uncompressedSize}`);
    }
    const actualCrc = crc32(raw);
    if (actualCrc !== expectedCrc) {
      throw new Error(`ZIP CRC32 mismatch for ${relPath}`);
    }

    totalUnpacked += raw.length;
    if (totalUnpacked > MAX_UNPACK_BYTES) {
      throw new Error(`ZIP unpacked size exceeds limit (${MAX_UNPACK_BYTES} bytes)`);
    }

    out.push({ path: relPath, data: raw });
  }

  return out;
}

/**
 * Safely extracts a ZIP Buffer into targetDir with path-traversal confinement.
 * Returns the sorted list of relative file paths written.
 */
export async function extractZipToDirectory(buf, targetDir) {
  const entries = unzipBuffer(buf);
  const root = path.resolve(targetDir);
  await fs.mkdir(root, { recursive: true });
  const written = [];
  for (const entry of entries) {
    const dest = path.resolve(root, entry.path);
    if (!dest.startsWith(root + path.sep)) {
      throw new Error(`Path escapes target directory: ${entry.path}`);
    }
    await fs.mkdir(path.dirname(dest), { recursive: true });
    await fs.writeFile(dest, entry.data);
    written.push(entry.path);
  }
  written.sort();
  return written;
}
