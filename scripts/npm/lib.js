import { mkdirSync, renameSync, writeFileSync } from "node:fs";
import { gunzipSync, inflateRawSync } from "node:zlib";
import { createHash } from "node:crypto";

import { REPOSITORY, VERSION, BIN_NAME, ARCH, PLATFORM, UNSUPPORTED_ARCH, UNSUPPORTED_PLATFORM, BIN_DIR, getExecFile } from "./constants.js";

/** The goreleaser archive for a platform and arch (see goreleaser.yaml). */
export function assetName(platform, arch) {
  return `${BIN_NAME}_${platform}_${arch}${platform === "windows" ? ".zip" : ".tar.gz"}`;
}

/** A file of the tagged release. A direct download: no GitHub API call, so no API rate limit. */
export function releaseURL(version, file) {
  return `https://github.com/${REPOSITORY}/releases/download/v${version}/${file}`;
}

/** The SHA-256 of file in a goreleaser checksums.txt ("<hex>  <name>" lines). */
export function checksumFor(text, file) {
  for (const line of text.split("\n")) {
    const [hash, name] = line.trim().split(/\s+/);
    if (name === file && /^[0-9a-f]{64}$/i.test(hash)) return hash.toLowerCase();
  }
  throw new Error(`checksums.txt has no entry for ${file}`);
}

/** Downloads, verifies and extracts the CLI binary. Rejects on any failure. */
export async function installBinaries() {
  if (!PLATFORM) throw UNSUPPORTED_PLATFORM;
  if (!ARCH) throw UNSUPPORTED_ARCH;

  const file = assetName(PLATFORM, ARCH);
  const expected = checksumFor((await download(releaseURL(VERSION, "checksums.txt"))).toString("utf8"), file);

  const archive = await download(releaseURL(VERSION, file));
  const actual = createHash("sha256").update(archive).digest("hex");
  if (actual !== expected) {
    throw new Error(`${file} does not match checksums.txt (expected ${expected}, got ${actual})`);
  }

  console.error(`Extracting ${file} to ${BIN_DIR}`);
  const binary = extractBinary(archive, file);
  mkdirSync(BIN_DIR, { recursive: true });
  // Renamed into place, so an interrupted install never leaves half a binary to run.
  const exe = getExecFile();
  writeFileSync(`${exe}.tmp`, binary, { mode: 0o755 });
  renameSync(`${exe}.tmp`, exe);
}

// Progress goes to stderr: runner.js installs on first use, where stdout is the CLI's (--json).
async function download(url) {
  console.error(`Downloading ${url}`);
  const res = await fetch(url);
  if (!res.ok) throw new Error(`GET ${url} failed: ${res.status} ${res.statusText}`);
  return Buffer.from(await res.arrayBuffer());
}

/**
 * The CLI binary inside the goreleaser archive file: squarecloud.exe of a
 * zip, squarecloud of a tar.gz. ponytail: reads only what goreleaser writes,
 * ustar entries and a zip without ZIP64 (archives are about 10 MB).
 */
export function extractBinary(archive, file) {
  const name = file.endsWith(".zip") ? `${BIN_NAME}.exe` : BIN_NAME;
  const found = file.endsWith(".zip") ? fromZip(archive, name) : fromTar(gunzipSync(archive), name);
  if (!found) throw new Error(`${name} not found in ${file}`);
  return found;
}

const text = (buf, start, length) => buf.toString("utf8", start, start + length).replace(/\0.*$/s, "");
const base = (path) => path.split("/").pop();

function fromTar(tar, name) {
  for (let at = 0; at + 512 <= tar.length && tar[at] !== 0; ) {
    const size = parseInt(text(tar, at + 124, 12).trim() || "0", 8);
    const type = tar[at + 156]; // "0" or NUL: a regular file
    const data = at + 512;
    if ((type === 0x30 || type === 0) && base(text(tar, at, 100)) === name) return tar.subarray(data, data + size);
    at = data + Math.ceil(size / 512) * 512;
  }
}

function fromZip(zip, name) {
  const end = zip.lastIndexOf(Buffer.from("PK\x05\x06", "latin1"));
  if (end < 0) throw new Error("not a zip archive");
  let at = zip.readUInt32LE(end + 16); // the central directory
  for (let i = zip.readUInt16LE(end + 10); i > 0 && zip.readUInt32LE(at) === 0x02014b50; i--) {
    const method = zip.readUInt16LE(at + 10);
    const size = zip.readUInt32LE(at + 20); // compressed
    const nameLength = zip.readUInt16LE(at + 28);
    const local = zip.readUInt32LE(at + 42);
    const entry = text(zip, at + 46, nameLength);
    at += 46 + nameLength + zip.readUInt16LE(at + 30) + zip.readUInt16LE(at + 32);
    if (base(entry) !== name) continue;

    const start = local + 30 + zip.readUInt16LE(local + 26) + zip.readUInt16LE(local + 28);
    const data = zip.subarray(start, start + size);
    if (method === 0) return data;
    if (method === 8) return inflateRawSync(data);
    throw new Error(`${entry} uses zip compression method ${method}`);
  }
}
