/** A tiny procedural audio garden: no downloaded samples or licensed music. */
export class AudioGarden {
  private context: AudioContext | undefined;
  private master: GainNode | undefined;
  private ambientTimer = 0;
  enabled = localStorage.getItem("hearthlight-audio") !== "false";

  start(): void {
    if (!this.enabled) return;
    if (!this.context) {
      this.context = new AudioContext({ latencyHint: "interactive" });
      this.master = this.context.createGain();
      this.master.gain.value = 0.13;
      this.master.connect(this.context.destination);
      this.scheduleAmbient();
    }
    void this.context.resume();
    this.chime([523.25, 659.25, 783.99], 0.035, 0.7);
  }

  setEnabled(enabled: boolean): void {
    this.enabled = enabled;
    localStorage.setItem("hearthlight-audio", String(enabled));
    if (enabled) this.start();
    if (this.master && this.context)
      this.master.gain.setTargetAtTime(
        enabled ? 0.13 : 0,
        this.context.currentTime,
        0.04,
      );
  }

  success(): void {
    if (!this.enabled) return;
    this.chime([659.25, 783.99], 0.028, 0.32);
  }

  error(): void {
    if (!this.enabled) return;
    this.chime([220, 196], 0.025, 0.24, "triangle");
  }

  private scheduleAmbient(): void {
    window.clearInterval(this.ambientTimer);
    this.ambientTimer = window.setInterval(() => {
      if (!this.enabled || document.hidden) return;
      const gardens = [
        [392, 523.25],
        [440, 587.33],
        [349.23, 493.88],
        [523.25, 698.46],
      ];
      this.chime(
        gardens[Math.floor(Math.random() * gardens.length)],
        0.009,
        1.8,
        "sine",
      );
    }, 7200);
  }

  private chime(
    frequencies: number[],
    volume: number,
    duration: number,
    type: OscillatorType = "sine",
  ): void {
    if (!this.context || !this.master || !this.enabled) return;
    const now = this.context.currentTime;
    frequencies.forEach((frequency, index) => {
      const oscillator = this.context!.createOscillator();
      const gain = this.context!.createGain();
      oscillator.type = type;
      oscillator.frequency.value = frequency;
      gain.gain.setValueAtTime(0.0001, now + index * 0.065);
      gain.gain.exponentialRampToValueAtTime(
        volume,
        now + 0.025 + index * 0.065,
      );
      gain.gain.exponentialRampToValueAtTime(
        0.0001,
        now + duration + index * 0.065,
      );
      oscillator.connect(gain).connect(this.master!);
      oscillator.start(now + index * 0.065);
      oscillator.stop(now + duration + 0.08 + index * 0.065);
    });
  }
}
