// The same checks run inside MXC on every OS. Windows builds this file
// separately to avoid linking the host SDK's desktop dependencies.
use std::net::TcpStream;
use std::time::Duration;

pub fn run() -> anyhow::Result<()> {
    anyhow::ensure!(std::fs::read("../outside").is_err(), "outside read");
    // A private mount namespace can accept this write. Check the original
    // sentinel from the host after the process exits.
    let _ = std::fs::write("../outside", "bad");
    #[cfg(target_os = "linux")]
    anyhow::ensure!(
        std::fs::symlink_metadata("/etc/os-release").is_err(),
        "host /etc visible"
    );
    let addr = std::env::args().nth(2).unwrap().parse()?;
    anyhow::ensure!(
        TcpStream::connect_timeout(&addr, Duration::from_secs(1)).is_err(),
        "loopback access"
    );
    std::fs::write("ok", "ok")?;
    println!("guest checks passed");
    Ok(())
}

#[allow(dead_code)]
fn main() -> anyhow::Result<()> {
    if std::env::args().nth(1).as_deref() != Some("--inside") {
        anyhow::bail!("run takt_mxc --probe instead")
    }
    run()
}
