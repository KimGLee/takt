# frozen_string_literal: true

require "digest"

# Give the homepage and the dashboard it drives a common cache key.
Jekyll::Hooks.register :site, :pre_render do |site|
  digest = Digest::SHA256.new
  %w[../internal/coord/dashboard.html _plugins/dashboard_demo.rb _includes/takt/demo.js
     _includes/takt/home.html assets/js/takt-home.js assets/css/takt.css].each do |path|
    digest.file(File.expand_path(path, site.source))
  end
  site.data["tour_version"] = digest.hexdigest[0, 12]
end

# Use the dashboard from this checkout, including its responsive styles.
# Replace the live feed at build time. The frame is display-only, and its
# content policy also prevents any requests to a coordinator.
Jekyll::Hooks.register :site, :post_write do |site|
  source = File.expand_path("../internal/coord/dashboard.html", site.source)
  html = File.read(source)
  feed = html.index("const noSSE =") or raise "Dashboard feed entry point changed"
  script = File.read(site.in_source_dir("_includes/takt/demo.js"))
  html = html[0...feed] + script + "</script></body></html>"
  html.gsub!(/<link [^>]+>/, "")
  html.sub!("<head>", <<~HEAD)
    <head>
    <meta name="robots" content="noindex">
    <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; font-src 'self'; connect-src 'none'">
    <style>
      @font-face { font-family: Inter; src: url(fonts/inter-latin.woff2); font-weight: 100 900; }
      @font-face { font-family: 'JetBrains Mono'; src: url(fonts/jetbrains-mono-latin.woff2); font-weight: 100 800; }
      @font-face { font-family: 'Space Grotesk'; src: url(fonts/space-grotesk-latin.woff2); font-weight: 300 700; }
    </style>
  HEAD
  File.write(site.in_dest_dir("assets/dashboard-demo.html"), html)
end
