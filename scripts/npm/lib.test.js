// Offline tests: node --test scripts/npm/lib.test.js (fetch is mocked).
import { test } from "node:test";
import assert from "node:assert/strict";
import { gzipSync } from "node:zlib";

import { ARCH, PLATFORM } from "./constants.js";
import { assetName, checksumFor, extractBinary, installBinaries, releaseURL } from "./lib.js";

test("asset names match the goreleaser archives", () => {
  assert.equal(assetName("linux", "amd64"), "squarecloud_linux_amd64.tar.gz");
  assert.equal(assetName("linux", "armv7"), "squarecloud_linux_armv7.tar.gz");
  assert.equal(assetName("darwin", "arm64"), "squarecloud_darwin_arm64.tar.gz");
  assert.equal(assetName("windows", "386"), "squarecloud_windows_386.zip");
});

test("release files come straight from the release, not the API", () => {
  assert.equal(
    releaseURL("1.2.3", "checksums.txt"),
    "https://github.com/squarecloudofc/cli/releases/download/v1.2.3/checksums.txt",
  );
});

test("checksum lookup is exact", () => {
  const a = "a".repeat(64);
  const b = "B".repeat(64);
  const text = `${a}  squarecloud_linux_amd64.tar.gz\r\n${b}  squarecloud_windows_amd64.zip\n\n`;
  assert.equal(checksumFor(text, "squarecloud_linux_amd64.tar.gz"), a);
  assert.equal(checksumFor(text, "squarecloud_windows_amd64.zip"), "b".repeat(64));
  assert.throws(() => checksumFor(text, "squarecloud_linux_386.tar.gz"), /no entry/);
  assert.throws(() => checksumFor(`${a}  x_squarecloud_linux_amd64.tar.gz`, "squarecloud_linux_amd64.tar.gz"), /no entry/);
  assert.throws(() => checksumFor(`not-a-hash  squarecloud_linux_amd64.tar.gz`, "squarecloud_linux_amd64.tar.gz"), /no entry/);
});

test("a failed download rejects instead of being swallowed", async (t) => {
  const urls = [];
  t.mock.method(globalThis, "fetch", async (url) => {
    urls.push(String(url));
    return new Response("rate limited", { status: 403, statusText: "Forbidden" });
  });
  await assert.rejects(installBinaries(), /403 Forbidden/);
  assert.ok(urls.every((u) => u.startsWith("https://github.com/squarecloudofc/cli/releases/download/")), urls.join());
});

test("a checksum mismatch rejects before anything is written", async (t) => {
  const file = assetName(PLATFORM, ARCH);
  t.mock.method(globalThis, "fetch", async (url) =>
    String(url).endsWith("/checksums.txt")
      ? new Response(`${"0".repeat(64)}  ${file}\n`)
      : new Response("tampered archive"),
  );
  await assert.rejects(installBinaries(), /does not match checksums\.txt/);
});

// Made with Go's archive/tar and archive/zip, as goreleaser makes them: a
// completions/ folder, the binary, LICENSE and README.md. The zip has data
// descriptors, so its local headers carry no sizes.
const TAR_GZ = "H4sIAAAAAAAA/+yWz0rEMBCHc/YpIp5dZ7o727NoD4J60CfItiMW+0ebFvTtpchgzVFoliXzBZomLYXyyzdM2bfvDY913/krsxIAADmRgR/CeR4GaQt7wgznfUTK0ViSD6zJ5Ec3GABZ/xf5EZlPhGX+i/vLg/Ovm/kiL66Zf5YF+dM+3xkLmv/q+V/YOWT7G/2ZPFFSwH9MbuCy6adKtuLX/23oPxKQ+h/F//MX98Z2cQzsoe7c8KV1IIk6cH93Uzw+F7I8jv9Igf+Q7VD9j+F/U5fcebYjf46qfBLK/xlPxfXtQ7Fpq2P6D3noP6H2/1H6/4Fd1bKan575iqKkzvcAGQ4YkgAWAAA=";
const ZIP = "UEsDBBQACAAIAABgil0AAAAAAAAAAAAAAAAhAAkAY29tcGxldGlvbnMvY29tcGxldGlvbnMtYmFzaC5iYXNoVVQFAAFAlBprABIA7f8jIGJhc2ggY29tcGxldGlvbgoDAFBLBwgs10aPGQAAABIAAABQSwMEFAAIAAgAAGCKXQAAAAAAAAAAAAAAAA8ACQBzcXVhcmVjbG91ZC5leGVVVAUAAUCUGmsAPwDA/01aIGZha2Ugc3F1YXJlY2xvdWQuZXhlIGJpbmFyeSwgTVogZmFrZSBzcXVhcmVjbG91ZC5leGUgYmluYXJ5CgMAUEsHCCtXJZtGAAAAPwAAAFBLAwQUAAgACAAAYIpdAAAAAAAAAAAAAAAABwAJAExJQ0VOU0VVVAUAAUCUGmsADQDy/2xpY2Vuc2UgdGV4dAoDAFBLBwi4y6xJFAAAAA0AAABQSwMEFAAIAAgAAGCKXQAAAAAAAAAAAAAAAAkACQBSRUFETUUubWRVVAUAAUCUGmsABwD4/3JlYWRtZQoDAFBLBwizkOQWDgAAAAcAAABQSwECFAAUAAgACAAAYIpdLNdGjxkAAAASAAAAIQAJAAAAAAAAAAAAAAAAAAAAY29tcGxldGlvbnMvY29tcGxldGlvbnMtYmFzaC5iYXNoVVQFAAFAlBprUEsBAhQAFAAIAAgAAGCKXStXJZtGAAAAPwAAAA8ACQAAAAAAAAAAAAAAcQAAAHNxdWFyZWNsb3VkLmV4ZVVUBQABQJQaa1BLAQIUABQACAAIAABgil24y6xJFAAAAA0AAAAHAAkAAAAAAAAAAAAAAP0AAABMSUNFTlNFVVQFAAFAlBprUEsBAhQAFAAIAAgAAGCKXbOQ5BYOAAAABwAAAAkACQAAAAAAAAAAAAAATwEAAFJFQURNRS5tZFVUBQABQJQaa1BLBQYAAAAABAAEABwBAACdAQAAAAA=";

test("the binary comes out of a goreleaser tar.gz and zip", () => {
  const tar = extractBinary(Buffer.from(TAR_GZ, "base64"), "squarecloud_linux_amd64.tar.gz");
  assert.equal(tar.toString(), "#!fake squarecloud binary\n");
  const zip = extractBinary(Buffer.from(ZIP, "base64"), "squarecloud_windows_amd64.zip");
  assert.equal(zip.toString(), "MZ fake squarecloud.exe binary, MZ fake squarecloud.exe binary\n");
});

test("an archive without the binary rejects", () => {
  assert.throws(() => extractBinary(Buffer.from(TAR_GZ, "base64"), "squarecloud_windows_amd64.zip"), /not a zip/);
  const empty = Buffer.alloc(1024); // two end-of-archive blocks
  assert.throws(() => extractBinary(gzipSync(empty), "squarecloud_linux_amd64.tar.gz"), /squarecloud not found/);
});
