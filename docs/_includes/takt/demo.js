// Sample status snapshots for the real dashboard. No coordinator or job controls.
document.body.inert = true;
firstRunHidden = true;
setLive('demo');
const scene = params.get('scene');
const ago = seconds => new Date(Date.now() - seconds * 1000).toISOString();

function sample(step) {
  const machines = [], running = [], queued = [], recent = [];
  function host(name, cores, ram, os = 'linux') {
    const m = { name, cores, os, online: true, mem_total_mb: ram * 1024,
      free_disk_gb: 480, jobs_cpu_cores: {}, jobs_mem_mb: {} };
    machines.push(m);
    return m;
  }
  function job(machine, kind, cores, gb, priority = 2, seconds = 43) {
    const j = { id: kind, kind, priority, needs: { cores, mem_mb: gb * 1024 },
      state: 'running', machine: machine.name, started_at: ago(seconds), created_at: ago(seconds + 2) };
    running.push(j);
    machine.jobs_cpu_cores[j.id] = cores;
    machine.jobs_mem_mb[j.id] = gb * 1024;
    return j;
  }
  function wait(kind, reason) {
    queued.push({ id: kind, kind, state: 'queued', priority: 2, needs: { cores: 4, mem_mb: 8192 },
      created_at: ago(12), wait_short: reason, wait_reason: reason });
  }
  expandedStats.clear();
  if (scene === 'fleet') {
    const ws = host('workstation', 24, 64), box = host('build-box', 12, 32);
    const mac = host('mac-mini', 10, 16, 'darwin'), vps = host('vps-1', 8, 16);
    if (step >= 1) job(ws, 'CLI tests', 5.8, 6.5, 2, 136);
    if (step >= 3) job(box, 'Release checks', 3.7, 2.9, 3, 104);
    if (step >= 5) job(mac, step < 11 ? 'iOS tests' : 'iOS UI tests', 4, 8, 2, step < 11 ? 92 : 3);
    if (step >= 7) job(vps, 'Web benchmark', 3.8, 2.2, 1, 21);
    if (step >= 9 && step < 11) wait('iOS UI tests', 'Xcode on mac-mini');
  } else if (scene === 'os') {
    const pc = host('build-box', 12, 32, 'windows'), mac = host('mac-mini', 10, 16, 'darwin');
    const vps = step >= 3 && host('vps-1', 8, 16);
    if (step >= 5) job(pc, 'Windows tests', 4, 8, 2, 77);
    if (step >= 7) job(mac, 'iOS tests', 4, 8);
    if (step >= 9) job(vps, 'API tests', 3, 3, 2, 8);
  } else if (scene === 'measure') {
    const m = host('laptop', 16, 32);
    expandedStats.add(m.name);
    for (const [kind, cores, used, asked, priority, seconds] of [
      ['Release checks', 2.6, 3.4, 10, 3, 141], ['API tests', 2.1, 2.9, 8, 2, 85],
      ['Web build', 2.3, 4.6, 10, 2, 49], ['CLI tests', 1.9, 2.7, 6, 2, 16], ['Web benchmark', 1.5, 1.6, 5, 1, 8]
    ]) {
      job(m, kind, cores, used, priority, seconds).needs = { cores: 4, mem_mb: asked * 1024 };
    }
  } else if (scene === 'agent') {
    const box = host('workstation', 12, 32);
    expandedStats.add(box.name);
    if (step >= 5 && step < 7) {
      const tests = job(box, 'API tests', 3.3, 1.2);
      tests.requested_by = 'Claude Code';
      tests.needs = { cores: 4, mem_mb: 3072 };
    }
    if (step >= 7) {
      recent.push({ id: 'api', kind: 'API tests', machine: box.name, requested_by: 'Claude Code',
        needs: { cores: 4, mem_mb: 3072 }, started_at: ago(48), ended_at: ago(2), state: 'done', exit_code: 0 });
      document.getElementById('log-panel').open = true;
    }
  } else if (scene === 'wake') {
    const gpu = host('gpu-box', 16, 32);
    if (step < 3) {
      Object.assign(gpu, { online: false, state: 'asleep', asleep_since: ago(2260) });
      if (step >= 1) wait('Video render', 'Waking gpu-box');
    } else {
      expandedStats.add(gpu.name);
      gpu.gpus = [{ vendor: 'nvidia', model: 'RTX 4090', mem_mb: 24576, mem_used_mb: 7400, util_known: true, util_pct: 86 }];
      gpu.gpu_mem_measured = true;
      gpu.vram = [{ name: 'RTX 4090', total_mb: 24576, used_mb: 7400, held_mb: 1024 }];
      job(gpu, 'Video render', 7, 9.6).needs.gpu_mem_mb = 8192;
      if (step >= 5) Object.assign(gpu, { interactive_on: true, interactive_cores: 2, interactive_mem_mb: 4096 });
    }
  }
  for (const m of machines) {
    const total = map => Object.values(map).reduce((a, b) => a + b, 0);
    const cpu = Math.round(total(m.jobs_cpu_cores) / m.cores * 100) + 3;
    m.cpu_use_pct = cpu;
    m.load_1 = cpu * m.cores / 100;
    const seed = m.name.charCodeAt(0) + m.cores;
    m.free_disk_gb = 120 + seed * 7 % 650;
    m.mem_avail_mb = m.mem_total_mb - total(m.jobs_mem_mb) - 1843;
    m.history = Array.from({ length: 20 }, (_, i) => {
      const load = .8 + .2 * Math.sin(i * seed);
      const io = Math.pow(Math.cos(seed + i * .79), 6);
      return {
        cpu_user: (cpu - 2) * load, cpu_sys: 2,
        disk_r: io * 4600000, disk_w: load * 440000,
        net_rx: load * 81000, net_tx: io * 21000,
        mem_pct: 100 * (1 - m.mem_avail_mb / m.mem_total_mb),
        gpu_util: (m.gpus?.[0].util_pct || 0) * load
      };
    });
    const last = m.history.at(-1);
    m.telemetry = { disk_io_known: true, net_known: true, disk_read_bps: last.disk_r,
      disk_write_bps: last.disk_w, net_rx_bps: last.net_rx, net_tx_bps: last.net_tx };
  }
  render({ machines, running, queued, recent, median_submit_sec: 2, p90_submit_sec: 17 });
}

window.addEventListener('message', event => {
  if (event.source !== parent || !Number.isInteger(event.data?.step)) return;
  document.documentElement.dataset.theme = event.data.dark ? 'dark' : 'light';
  sample(event.data.step);
});
new ResizeObserver(() => {
  parent.postMessage({ height: document.body.offsetHeight }, '*');
}).observe(document.body);
