# frozen_string_literal: true

# Run with the root of a versioned docs build. No network requests.
require "tmpdir"
require_relative "indexnow"

site = ARGV.fetch(0)
key = IndexNow.find_key(site)
sitemap = File.read(File.join(site, "sitemap.xml"))
entries = IndexNow.parse(sitemap)
raise "Expected stable URLs only" unless entries.keys.all? { |url| url.start_with?("https://takt.now/") && !url.include?("/next/") }
targets = %w[agent-cleanup claude-code-usage-monitor codex-usage-dashboard how-it-works]
targets.each do |slug|
  raise "Missing Git date for #{slug}" unless entries.fetch("https://takt.now/#{slug}/")
end

live = {}
IndexNow.define_singleton_method(:fetch) { |_| live[:key] }
IndexNow.define_singleton_method(:live_sitemap) { |_| live.fetch(:entries) }
Dir.mktmpdir do |dir|
  path = File.join(dir, "plan.json")
  plan = lambda do
    IndexNow.plan(site, path)
    JSON.parse(File.read(path)).fetch("urlList")
  end
  raise "First deployment missed URLs" unless plan.call == entries.keys
  live[:key] = key
  live[:entries] = entries.dup
  raise "Resubmitted unchanged pages" unless plan.call.empty?
  changed = "https://takt.now/how-it-works/"
  live[:entries][changed] = nil
  raise "Wrong incremental submission" unless plan.call == [changed]
end
