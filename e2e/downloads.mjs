// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// A stand-in for the servers the app downloads its models from (TRANSCRIBE_DOWNLOAD_URL). It has the
// recognition runtime and every model that is a single file without a checksum, each with made-up
// content: the app only checks that they exist.
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';

const LIBS = ['sherpa-onnx-c-api.dll', 'libsherpa-onnx-c-api.dylib', 'libsherpa-onnx-c-api.so'];

function runtimeArchive() {
  const dir = mkdtempSync(join(tmpdir(), 'tx-runtime-'));
  try {
    mkdirSync(join(dir, 'runtime', 'lib'), { recursive: true });
    for (const f of LIBS) writeFileSync(join(dir, 'runtime', 'lib', f), '');
    const r = spawnSync('tar', ['-cjf', 'runtime.tar.bz2', 'runtime'], { cwd: dir, encoding: 'utf8' });
    if (r.status !== 0) throw new Error(`tar: ${r.error ?? r.stderr}`);
    return readFileSync(join(dir, 'runtime.tar.bz2'));
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/**
 * Returns { url, refuse, hold, stop }.
 * refuse(status): every download fails with this HTTP status from now on; 0 lets them succeed.
 * hold(file): the download of that file stands still halfway until the function returned is called.
 */
export async function startDownloads() {
  const runtime = runtimeArchive();
  const held = new Map();
  let status = 0;
  const server = createServer(async (req, res) => {
    const file = basename(new URL(req.url, 'http://x').pathname);
    const body = status ? null : file.endsWith('.onnx') ? Buffer.alloc(200_000) : /^sherpa-onnx-v.*\.tar\.bz2$/.test(file) ? runtime : null;
    if (!body) return void res.writeHead(status || 404).end();
    res.writeHead(200, { 'Content-Length': body.length });
    const half = body.length >> 1;
    res.write(body.subarray(0, half));
    await held.get(file);
    res.end(body.subarray(half));
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  return {
    url: `http://127.0.0.1:${server.address().port}`,
    refuse: s => { status = s; },
    hold: file => {
      let release;
      held.set(file, new Promise(resolve => { release = resolve; }));
      return release;
    },
    stop: () => { server.closeAllConnections(); server.close(); },
  };
}
