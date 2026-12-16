---
layout: home
title: Takt
markdown_styles: false
seo:
  title: "Open-source job scheduler for coding agents"
description: "Run Claude Code and Codex in parallel. Takt queues builds and tests, protects agent sessions and puts idle Linux, Mac and Windows machines to work."
permalink: /
---

{::nomarkdown}
{% comment %}
The hero is shared across versions. Keep each release’s own feature demos.
Through v0.1.6 the include also contains the old hero. Drop the split
and preview link once the stable release uses the separate hero.
{% endcomment %}
{% capture story %}{% include takt/home.html %}{% endcapture %}
<div class="tk">

<header class="tk-hero">
  <img class="tk-mark light-only" src="{{ '/assets/images/mark-light.svg' | relative_url }}" alt="" width="72" height="72">
  <img class="tk-mark dark-only" src="{{ '/assets/images/mark-dark.svg' | relative_url }}" alt="" width="72" height="72">
  <h1>Run more coding agents.<br>Keep your laptop&nbsp;fast.</h1>
  <p class="tk-sub">Your fifth agent has no idea what the first four are doing. Takt does. It schedules builds and tests for Claude Code and Codex on one computer or across every machine you own.</p>

  {% include takt/install_box.html %}
  <p class="tk-star">{% include github_star_button.html show_count=true %}{% include github_sponsor_button.html %}</p>
  <p class="tk-after">Free and open source · <a href="{{ '/installing/' | relative_url }}">Install guide</a> · <a href="{{ '/overview/' | relative_url }}">Docs</a></p>
  {% if story contains '</header>' %}
  <p class="tk-after"><a href="/next/#herdr">Preview the Herdr sidebar and agent usage limits</a></p>
  {% else %}
  <p class="tk-after"><a href="{{ '/dashboard/' | relative_url }}">See the dashboard</a> · <a href="#herdr">Explore Takt for Herdr</a></p>
  {% endif %}
  {%- if site.data.launch.post_url and site.data.launch.post_url != "" %}
  <p class="tk-post"><a href="{{ site.data.launch.post_url }}">{{ site.data.launch.post_title }}</a></p>
  {%- endif %}
</header>

{{ story | split: '</header>' | last }}
{:/nomarkdown}
