// Optional adapter built as an example in a checkout of mxc-sdk.
// The worker sends one versioned request on stdin. No shell runs on the
// host and no job-controlled variable enters this process's environment.
use mxc_sdk::v1::{
    self, ContainerRequest, FilesystemPolicy, NetworkAction, NetworkEgressPolicy,
    NetworkIngressPolicy, NetworkPolicy, WaitResult,
};
use std::io::{self, Read};
use std::net::{TcpListener, TcpStream};
use std::path::Path;
use std::time::Duration;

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
    }
    ro.extend(job.objects);
    Ok(ContainerRequest {
        timeout_ms: Some(job.timeout.saturating_mul(1000)),
        working_directory: Some(dir.to_string_lossy().into_owned()),
        environment: Some(env),
        inherit_default_environment: Some(false),
        filesystem: Some(FilesystemPolicy {
            readwrite_paths: vec![root.to_string_lossy().into_owned()],
            readonly_paths: ro,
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
    std::fs::copy(std::env::current_exe()?, workspace.join(executable))?;
    let listener = TcpListener::bind("127.0.0.1:0")?;
    std::fs::write(tmp.path().join("outside"), "sentinel")?;
    let dir = workspace.to_string_lossy().into_owned();
    let command = format!("./{executable} --inside {}", listener.local_addr()?);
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
        "isolation probe failed: {}",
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
        Some("--inside") => {
            anyhow::ensure!(std::fs::read("../outside").is_err(), "outside read");
            // A private mount namespace can accept this write. Check the
            // original sentinel from the host after the process exits.
            let _ = std::fs::write("../outside", "bad");
            let addr = std::env::args().nth(2).unwrap().parse()?;
            anyhow::ensure!(
                TcpStream::connect_timeout(&addr, Duration::from_secs(1)).is_err(),
                "loopback access"
            );
            std::fs::write("ok", "ok")?;
            return Ok(());
        }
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
