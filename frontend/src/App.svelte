<script>
  import { onMount, untrack } from 'svelte'

  // Warna per versi backend: terlihat jelas saat rolling update v1 -> v2
  const WARNA_VERSI = { v1: '#2563eb', v2: '#ea580c' }
  const warna = (v) => WARNA_VERSI[v] ?? '#64748b'

  let info = $state(null)          // jawaban /api/info terakhir
  let infoError = $state('')
  let kunjungan = $state(null)     // penghitung dari Redis
  let kunjunganError = $state('')
  let frontendPod = $state('-')    // Pod nginx yang menyajikan halaman ini

  let hitungan = $state({})        // { namaPod: { jumlah, versi } }
  let gagal = $state(0)
  let sedangKirim = $state(false)
  let pantau = $state(false)
  let jumlahRequest = $state(50)

  let urutan = $derived(
    Object.entries(hitungan).sort((a, b) => b[1].jumlah - a[1].jumlah)
  )
  let maksimum = $derived(Math.max(1, ...urutan.map(([, d]) => d.jumlah)))
  let total = $derived(urutan.reduce((s, [, d]) => s + d.jumlah, 0))

  async function ambilJSON(url, opsi = {}) {
    const res = await fetch(url, { cache: 'no-store', ...opsi })
    const data = await res.json().catch(() => ({}))
    if (!res.ok) throw new Error(data.error ?? `HTTP ${res.status}`)
    return data
  }

  async function muatInfo() {
    try {
      info = await ambilJSON('/api/info')
      infoError = ''
    } catch (e) {
      infoError = 'Backend belum bisa dihubungi: ' + e.message
    }
  }

  async function catatKunjungan() {
    try {
      const data = await ambilJSON('/api/kunjungan', { method: 'POST' })
      kunjungan = data.kunjungan
      kunjunganError = ''
    } catch (e) {
      kunjunganError = e.message
    }
  }

  async function muatFrontendPod() {
    try {
      const data = await ambilJSON('/frontend-info')
      frontendPod = data.pod ?? '(mode dev)'
    } catch {
      frontendPod = '(mode dev)'
    }
  }

  // Kirim n request ke /api/info, 5 sekaligus, lalu hitung Pod mana yang menjawab
  async function kirimRequest(n, reset = true) {
    if (sedangKirim) return
    sedangKirim = true
    const hasil = {}
    let error = 0
    let sisa = n
    const pekerja = Array.from({ length: 5 }, async () => {
      while (sisa > 0) {
        sisa--
        try {
          const d = await ambilJSON('/api/info')
          hasil[d.pod] ??= { jumlah: 0, versi: d.versi }
          hasil[d.pod].jumlah++
          hasil[d.pod].versi = d.versi
        } catch {
          error++
        }
      }
    })
    await Promise.all(pekerja)
    if (reset) {
      hitungan = hasil
      gagal = error
    }
    sedangKirim = false
  }

  // Mode pantau: tiap 2 detik kirim 20 request. Cocok saat rolling update dan HPA.
  $effect(() => {
    if (!pantau) return
    untrack(() => kirimRequest(20))
    const timer = setInterval(() => {
      kirimRequest(20)
      muatInfo()
    }, 2000)
    return () => clearInterval(timer)
  })

  onMount(() => {
    muatInfo()
    catatKunjungan()
    muatFrontendPod()
  })
</script>

<main>
  <header>
    <div>
      <p class="eyebrow">Praktikum Pertemuan 6 · Kubernetes dengan MicroK8s</p>
      <h1>Portal KRS Mini</h1>
    </div>
    <span class="badge" style:background={warna(info?.versi)}>
      backend {info?.versi ?? '...'}
    </span>
  </header>

  <section class="kartu-grid">
    <article class="kartu">
      <h2>Frontend (Svelte + nginx)</h2>
      <p class="label">Halaman ini disajikan oleh Pod</p>
      <p class="nilai mono">{frontendPod}</p>
    </article>

    <article class="kartu">
      <h2>Backend (Go)</h2>
      {#if infoError}
        <p class="error">{infoError}</p>
      {:else if info}
        <p class="label">Dijawab oleh Pod</p>
        <p class="nilai mono">{info.pod}</p>
        <p class="kecil">Versi {info.versi} · jam {info.waktu}</p>
      {:else}
        <p class="kecil">Memuat...</p>
      {/if}
      <button class="sekunder" onclick={muatInfo}>Tanya lagi</button>
    </article>

    <article class="kartu">
      <h2>Redis</h2>
      {#if kunjunganError}
        <p class="error">{kunjunganError}</p>
      {:else}
        <p class="label">Total kunjungan</p>
        <p class="nilai">{kunjungan ?? '...'}</p>
      {/if}
      <p class="kecil">Status: {info?.redis ?? '-'}</p>
      <button class="sekunder" onclick={catatKunjungan}>Tambah kunjungan</button>
    </article>
  </section>

  <section class="kartu">
    <div class="judul-baris">
      <div>
        <h2>Uji pembagian beban</h2>
        <p class="kecil">
          Service <code>backend</code> membagi request ke semua Pod. Setiap batang = satu Pod,
          warnanya menunjukkan versi.
        </p>
      </div>
      <div class="kontrol">
        <select bind:value={jumlahRequest} disabled={pantau}>
          <option value={20}>20 request</option>
          <option value={50}>50 request</option>
          <option value={100}>100 request</option>
        </select>
        <button onclick={() => kirimRequest(jumlahRequest)} disabled={sedangKirim || pantau}>
          {sedangKirim && !pantau ? 'Mengirim...' : 'Kirim'}
        </button>
        <label class="toggle">
          <input type="checkbox" bind:checked={pantau} />
          Pantau terus (20 request / 2 detik)
        </label>
      </div>
    </div>

    {#if urutan.length === 0}
      <p class="kosong">Belum ada data. Klik <b>Kirim</b> atau nyalakan <b>Pantau terus</b>.</p>
    {:else}
      <ul class="batang">
        {#each urutan as [pod, d] (pod)}
          <li>
            <span class="nama mono">{pod}</span>
            <span class="track">
              <span class="isi" style:width="{(d.jumlah / maksimum) * 100}%" style:background={warna(d.versi)}></span>
            </span>
            <span class="angka">{d.jumlah} <small>{d.versi}</small></span>
          </li>
        {/each}
      </ul>
      <p class="kecil">
        {urutan.length} Pod menjawab {total} request
        {#if gagal > 0}<span class="error"> · {gagal} request gagal</span>{/if}
      </p>
    {/if}

    <div class="legenda">
      <span><i style:background={WARNA_VERSI.v1}></i> v1</span>
      <span><i style:background={WARNA_VERSI.v2}></i> v2</span>
    </div>
  </section>
</main>

<style>
  :global(body) {
    margin: 0;
    font-family: system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif;
    background: #f1f5f9;
    color: #0f172a;
  }
  main { max-width: 960px; margin: 0 auto; padding: 32px 20px 48px; }
  header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
  h1 { margin: 4px 0 0; font-size: 2rem; }
  h2 { margin: 0 0 12px; font-size: 1rem; }
  .eyebrow { margin: 0; font-size: 0.8rem; letter-spacing: 0.06em; text-transform: uppercase; color: #64748b; }
  .badge { color: white; padding: 6px 14px; border-radius: 999px; font-weight: 600; background: #64748b; }
  .kartu-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 16px; margin-bottom: 16px; }
  .kartu { background: white; border: 1px solid #e2e8f0; border-radius: 12px; padding: 20px; display: flex; flex-direction: column; gap: 4px; }
  .label { margin: 0; font-size: 0.85rem; color: #64748b; }
  .nilai { margin: 0; font-size: 1.4rem; font-weight: 700; word-break: break-all; }
  .kecil { margin: 4px 0; font-size: 0.85rem; color: #475569; }
  .mono { font-family: ui-monospace, 'SFMono-Regular', Menlo, Consolas, monospace; font-size: 1rem; }
  .error { color: #dc2626; font-size: 0.85rem; margin: 0; }
  button { margin-top: 8px; align-self: flex-start; border: none; background: #0f172a; color: white; padding: 8px 16px; border-radius: 8px; font-weight: 600; cursor: pointer; }
  button:disabled { opacity: 0.5; cursor: not-allowed; }
  button.sekunder { background: #e2e8f0; color: #0f172a; }
  select { padding: 7px 10px; border-radius: 8px; border: 1px solid #cbd5e1; }
  .judul-baris { display: flex; justify-content: space-between; gap: 16px; flex-wrap: wrap; margin-bottom: 16px; }
  .kontrol { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .kontrol button { margin-top: 0; }
  .toggle { font-size: 0.85rem; display: flex; align-items: center; gap: 6px; }
  .kosong { color: #64748b; padding: 24px 0; text-align: center; }
  .batang { list-style: none; padding: 0; margin: 0 0 8px; display: flex; flex-direction: column; gap: 10px; }
  .batang li { display: grid; grid-template-columns: minmax(160px, 260px) 1fr 70px; align-items: center; gap: 12px; }
  .nama { font-size: 0.85rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .track { background: #f1f5f9; border-radius: 6px; height: 22px; overflow: hidden; }
  .isi { display: block; height: 100%; border-radius: 6px; transition: width 0.4s ease; }
  .angka { font-weight: 700; text-align: right; }
  .angka small { font-weight: 400; color: #64748b; }
  .legenda { display: flex; gap: 16px; font-size: 0.8rem; color: #475569; margin-top: 8px; }
  .legenda i { display: inline-block; width: 12px; height: 12px; border-radius: 3px; vertical-align: -1px; margin-right: 4px; }
</style>
