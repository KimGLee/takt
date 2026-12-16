# frozen_string_literal: true

# Use the social image shipped with this version of the docs.
Jekyll::Hooks.register :site, :after_init do |site|
  theme = site.config["jekyll_vitepress"] ||= {}
  seo = theme["seo"] ||= {}
  seo["image"] = {
    "path" => "/assets/images/og.png",
    "alt" => "Takt job dashboard beside the headline “Run more coding agents. Keep your computer fast.”",
    "width" => 1200,
    "height" => 630
  }
end
