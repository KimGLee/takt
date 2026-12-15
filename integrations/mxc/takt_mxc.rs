// Release adapter built separately from the Go development binary.
// The worker sends one versioned request on stdin. No shell runs on the
// host and no job-controlled variable enters this process's environment.
use mxc_sdk::v1::{
    self, ContainerRequest, FilesystemPolicy, NetworkAction, NetworkEgressPolicy,
    NetworkIngressPolicy, NetworkPolicy, WaitResult,
};
use std::io::{self, Read};
use std::net::TcpListener;
use std::path::Path;
#[path = "takt_mxc_check.rs"]
mod check;

#[derive(serde::Deserialize)]
#[serde(deny_unknown_fields)]
struct Job {
    version: u8,
    root: String,
    objects: Vec<String>,
    dir: String,
    command: String,
    env: Vec<String>,
    timeout: u32,
}

// Rust canonicalizes Windows paths to the verbatim namespace. cmd.exe
// treats those as UNC paths and silently changes to the Windows folder.
fn guest_path(path: &Path) -> anyhow::Result<String> {
    let path = path
        .to_str()
        .ok_or_else(|| anyhow::anyhow!("invalid workspace path"))?;
    #[cfg(windows)]
    let path = {
        let p = path.strip_prefix(r"\\?\").unwrap_or(path);
        anyhow::ensure!(
            p.as_bytes().get(1) == Some(&b':') && p.as_bytes().get(2) == Some(&b'\\'),
            "MXC requires a local drive"
        );
        p
    };
    Ok(path.to_string())
}

fn request(job: Job) -> anyhow::Result<ContainerRequest> {
    anyhow::ensure!(job.version == 1, "unsupported Takt MXC protocol");
    let root = Path::new(&job.root).canonicalize()?;
    let dir = Path::new(&job.dir).canonicalize()?;
    anyhow::ensure!(
        dir.starts_with(&root) && root.parent().is_some(),
        "invalid workspace"
    );
    let mut env = Vec::new();
    for entry in &job.env {
        let (key, value) = entry
            .split_once('=')
            .ok_or_else(|| anyhow::anyhow!("invalid environment"))?;
        env.push((key.to_owned(), value.to_owned()));
    }
    let mut ro: Vec<String> = [
        "/usr",
        "/bin",
        "/lib",
        "/lib64",
        "/sbin",
        "/System",
        "/Library/Developer",
        "/Applications/Xcode.app",
        "/opt/homebrew",
    ]
    .into_iter()
    .filter(|p| Path::new(p).exists())
    .map(String::from)
    .collect();
    if cfg!(windows) {
        ro.clear();
        // Windows process containers require these even with inheritance
        // disabled. Keep their writable profile and temp data in the job.
        let system = std::env::var("SystemRoot")?;
        env.retain(|(key, _)| {
            !["SYSTEMROOT", "LOCALAPPDATA", "TEMP", "TMP"]
                .iter()
                .any(|k| key.eq_ignore_ascii_case(k))
        });
        env.push(("SYSTEMROOT".into(), system.clone()));
        for key in ["LOCALAPPDATA", "TEMP", "TMP"] {
            env.push((key.into(), guest_path(&root)?));
        }
        if !env.iter().any(|(key, _)| key.eq_ignore_ascii_case("PATH")) {
            env.push(("PATH".into(), format!(r"{system}\System32;{system}")));
        }
    }
    // Bubblewrap normally shares all readable host configuration. Share
    // only the loader cache, identity database and local time with jobs.
    let mut denied = Vec::new();
    if cfg!(target_os = "linux") {
        denied.push("/etc".to_string());
        for path in [
            "/etc/ld.so.cache",
            "/etc/passwd",
            "/etc/group",
            "/etc/localtime",
        ] {
            if Path::new(path).is_file() {
                ro.push(path.to_string());
            }
        }
    }
    ro.extend(job.objects);
    Ok(ContainerRequest {
        timeout_ms: Some(job.timeout.saturating_mul(1000)),
        working_directory: Some(guest_path(&dir)?),
        environment: Some(env),
        inherit_default_environment: Some(false),
        filesystem: Some(FilesystemPolicy {
            readwrite_paths: vec![guest_path(&root)?],
            readonly_paths: ro,
            denied_paths: denied,
            ..Default::default()
        }),
        network: Some(NetworkPolicy {
            egress: Some(NetworkEgressPolicy {
                default: Some(NetworkAction::Deny),
                ..Default::default()
            }),
            ingress: Some(NetworkIngressPolicy {
                default: Some(NetworkAction::Deny),
                host_loopback: Some(NetworkAction::Deny),
            }),
            ..Default::default()
        }),
        ..ContainerRequest::new(job.command)
    })
}

fn probe() -> anyhow::Result<()> {
    let tmp = tempfile::tempdir()?;
    let workspace = tmp.path().join("workspace");
    std::fs::create_dir(&workspace)?;
    let executable = if cfg!(windows) { "check.exe" } else { "check" };
    // The Windows SDK links desktop DLLs that cannot load inside a
    // headless process container. Keep the guest check std-only.
    let mut source = std::env::current_exe()?;
    if cfg!(windows) {
        source.set_file_name("takt_mxc_check.exe");
    }
    std::fs::copy(source, workspace.join(executable))?;
    let listener = TcpListener::bind("127.0.0.1:0")?;
    std::fs::write(tmp.path().join("outside"), "sentinel")?;
    let dir = workspace.to_string_lossy().into_owned();
    let launcher = if cfg!(windows) {
        r"cmd.exe /d /c .\"
    } else {
        "./"
    };
    let command = format!("{launcher}{executable} --inside {}", listener.local_addr()?);
    let r = v1::run(
        request(Job {
            version: 1,
            root: dir.clone(),
            objects: vec![],
            dir,
            command,
            env: vec![],
            timeout: 5,
        })?,
        Default::default(),
    )?;
    anyhow::ensure!(
        matches!(r.outcome, WaitResult::Exited(0)) && workspace.join("ok").is_file(),
        "isolation probe failed: {:?}, workspace write {}, {} {}",
        r.outcome,
        workspace.join("ok").is_file(),
        String::from_utf8_lossy(&r.stdout),
        String::from_utf8_lossy(&r.stderr)
    );
    anyhow::ensure!(
        std::fs::read_to_string(tmp.path().join("outside"))? == "sentinel",
        "outside host write"
    );
    println!("takt-mxc-v1");
    Ok(())
}

fn main() -> anyhow::Result<()> {
    match std::env::args().nth(1).as_deref() {
        Some("--probe") => return probe(),
        Some("--inside") => return check::run(),
        _ => {}
    }
    let mut input = Vec::new();
    io::stdin().read_to_end(&mut input)?;
    let mut process = v1::spawn(
        request(serde_json::from_slice(&input)?)?,
        Default::default(),
    )?;
    drop(process.take_stdin());
    let mut stdout = process.take_stdout().unwrap();
    let mut stderr = process.take_stderr().unwrap();
    let a = std::thread::spawn(move || io::copy(&mut stdout, &mut io::stdout()));
    let b = std::thread::spawn(move || io::copy(&mut stderr, &mut io::stderr()));
    let status = process.wait()?;
    a.join().unwrap()?;
    b.join().unwrap()?;
    std::process::exit(match status {
        WaitResult::Exited(code) => code,
        WaitResult::TimedOut => 124,
    })
}
