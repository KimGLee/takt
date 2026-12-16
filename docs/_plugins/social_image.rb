# frozen_string_literal: true

# The link preview image (og:image and twitter:image) for every page without
# its own. It lives here rather than in _config.yml so that
# versions.overlay can carry it, with assets/images/og.png, into the released
# docs at takt.now/, which are built from the latest tag's own files.
Jekyll::Hooks.register :site, :after_init do |site|
  theme = site.config["jekyll_vitepress"] ||= {}
  seo = theme["seo"] ||= {}
  seo["image"] = {
    "path" => "/assets/images/og.png",
    "alt" => "Takt job dashboard beside the headline “Run more coding agents. Keep your laptop fast.”",
    "width" => 1200,
    "height" => 630
  }
end
