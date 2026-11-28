import { afterEach, describe, expect, it, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { checkFile, deleteFile, downloadLink, fetchLimits, uploadFile, viewExpired } from './upload';

const json = (status: number, body: unknown) =>
	new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const limits = { maxSize: 1024 * 1024, types: ['image/png'] };

afterEach(() => vi.unstubAllGlobals());

describe('checkFile', () => {
	it('refuses an empty file, a big one and a type that is not accepted', () => {
		expect(checkFile(new File([], 'a.png', { type: 'image/png' }), limits)).toMatch(/empty/);
		expect(checkFile(new File([new Uint8Array(2 * 1024 * 1024)], 'a.png', { type: 'image/png' }), limits)).toMatch(/larger/);
		expect(checkFile(new File(['x'], 'a.html', { type: 'text/html' }), limits)).toMatch(/not accepted/);
		expect(checkFile(new File(['x'], 'a.png', { type: 'image/png' }), limits)).toBeNull();
	});
});

describe('fetchLimits', () => {
	it('takes the size and types from the API, which is the only source of them', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => json(200, { max_size: 25 * 1024 * 1024, types: ['audio/flac', 'audio/ogg'] })));
		const res = await fetchLimits();
		expect(res).toEqual({ ok: true, limits: { maxSize: 25 * 1024 * 1024, types: ['audio/flac', 'audio/ogg'] } });
		expect(checkFile(new File(['x'], 'a.ogg', { type: 'audio/ogg' }), (res as { limits: never }).limits)).toBeNull();
	});

	// A number written in the client is the drift this exists to prevent: the web once enforced
	// 200 MiB while the API enforced 25 MiB. Keep this in the app's copy of the test.
	it('has no size or type limit of its own in the client source', () => {
		const source = readFileSync(new URL('./upload.ts', import.meta.url), 'utf8')
			.replace(/\/\*[\s\S]*?\*\//g, '')
			.replace(/\/\/.*$/gm, '');
		expect(source).not.toMatch(/\b(MAX_SIZE|MAX_BYTES|MAX_FILE)\w*\b/);
		expect(source).not.toMatch(/\d+\s*\*\s*1024\s*\*\s*1024|\d+\s*<<\s*20|\b\d{7,}\b/);
		expect(source).not.toMatch(/['"](image|audio|video|application)\/[a-z0-9.+-]+['"]/);
	});
});

describe('uploadFile', () => {
	it('asks the API, PUTs the bytes to the signed URL with its headers, then completes', async () => {
		const calls: Array<[string, RequestInit]> = [];
		vi.stubGlobal(
			'fetch',
			vi.fn(async (url: string, init: RequestInit) => {
				calls.push([url, init]);
				if (url === '/api/records/r1/files') {
					return json(201, {
						file_id: 'f1',
						name: 'a.png',
						upload: { method: 'PUT', url: 'https://bucket.example/o/r1/f1?sig', headers: { 'Content-Type': 'image/png' }, expires_at: '' }
					});
				}
				if (url.startsWith('https://bucket.example')) return new Response(null, { status: 200 });
				return json(200, { id: 'f1', name: 'a.png', content_type: 'image/png', size: 1 });
			})
		);
		const file = new File(['x'], 'a.png', { type: 'image/png' });
		const out = await uploadFile('r1', file);
		expect(out).toMatchObject({ ok: true, file: { id: 'f1' } });
		expect(JSON.parse(calls[0]![1].body as string)).toEqual({ name: 'a.png', content_type: 'image/png', size: 1 });
		expect(calls[1]![0]).toBe('https://bucket.example/o/r1/f1?sig');
		expect(calls[1]![1]).toMatchObject({ method: 'PUT', headers: { 'Content-Type': 'image/png' }, body: file });
		expect(calls[2]![0]).toBe('/api/records/r1/files/f1/complete');
	});

	it('shows the API refusal and never touches the bucket', async () => {
		const fetch = vi.fn(async () => json(422, { error: 'the file is larger than 10 bytes' }));
		vi.stubGlobal('fetch', fetch);
		const out = await uploadFile('r1', new File(['x'], 'a.png', { type: 'image/png' }));
		expect(out).toEqual({ ok: false, code: '422', message: 'the file is larger than 10 bytes' });
		expect(fetch).toHaveBeenCalledTimes(1);
	});

	it('does not complete when the bucket refuses the PUT', async () => {
		const fetch = vi.fn(async (url: string) =>
			url.startsWith('/api/')
				? json(201, { file_id: 'f1', name: 'a', upload: { method: 'PUT', url: 'https://bucket.example/k', expires_at: '' } })
				: new Response(null, { status: 403 })
		);
		vi.stubGlobal('fetch', fetch);
		const out = await uploadFile('r1', new File(['x'], 'a.png', { type: 'image/png' }));
		expect(out.ok).toBe(false);
		expect(fetch).toHaveBeenCalledTimes(2);
	});
});

describe('file views', () => {
	it('treats a missing, bad or nearly expired expiry as expired', () => {
		const now = Date.parse('2026-11-23T10:00:00Z');
		expect(viewExpired({ expires_at: '2026-11-23T10:10:00Z' }, now)).toBe(false);
		expect(viewExpired({ expires_at: '2026-11-23T10:00:20Z' }, now)).toBe(true);
		expect(viewExpired({ expires_at: '' }, now)).toBe(true);
	});
});

describe('links and delete', () => {
	it('encodes the ids in a download link', () => {
		expect(downloadLink('a/b', 'f 1')).toBe('/api/records/a%2Fb/files/f%201?redirect=1');
	});

	it('deletes through the API', async () => {
		const fetch = vi.fn(async () => new Response(null, { status: 204 }));
		vi.stubGlobal('fetch', fetch);
		expect(await deleteFile('r1', 'f1')).toEqual({ ok: true });
		expect((fetch.mock.calls[0] as unknown as [string, RequestInit])[1].method).toBe('DELETE');
	});
});
