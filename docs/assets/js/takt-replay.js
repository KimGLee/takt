// The example is readable in full without JavaScript or motion.
const demo = document.querySelector('.tk-replay');
if (demo && 'IntersectionObserver' in window && demo.animate) {
  const button = demo.querySelector('button');
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const steps = demo.querySelectorAll('.tk-request code, .tk-request span, .tk-result');
  function play() {
    if (reduced.matches) return;
    steps.forEach((step, index) => {
      step.getAnimations().forEach(animation => animation.cancel());
      const typing = step.matches('code');
      step.animate(typing ? { clipPath: ['inset(0 100% 0 0)', 'inset(0)'] } : { opacity: [0, 1] }, {
        delay: index * 710,
        duration: typing ? 640 : 200,
        easing: typing ? 'steps(28)' : 'ease-out',
        fill: 'backwards'
      });
    });
  }
  const observer = new IntersectionObserver(([entry]) => {
    if (!entry.isIntersecting) return;
    observer.disconnect();
    play();
  }, { threshold: 0.45 });
  observer.observe(demo);
  button.hidden = reduced.matches;
  button.addEventListener('click', play);
  reduced.addEventListener('change', () => {
    button.hidden = reduced.matches;
    if (reduced.matches) steps.forEach(step => step.getAnimations().forEach(a => a.cancel()));
  });
}
