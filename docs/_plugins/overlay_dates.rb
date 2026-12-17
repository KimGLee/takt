# frozen_string_literal: true

require "fileutils"
# Stable builds run in a tag worktree. Guides copied from main look dirty
# there, so their sitemap dates disappear and IndexNow misses later edits.
Jekyll::Hooks.register :site, :post_read do |site|
  source = File.dirname(ENV.fetch("BUNDLE_GEMFILE", ""))
  next unless File.file?(File.join(source, "_config.yml"))
  next if File.identical?(site.source, source)

  dates = Jekyll::VitePressTheme::LastUpdated.build_git_index(source)
  site.documents.each do |doc|
    original = File.join(source, doc.relative_path)
    next unless File.file?(original) && FileUtils.compare_file(original, doc.path)

    modified = dates.time_for(File.realpath(original))
    doc.data["date_modified"] ||= modified if modified
  end
end
