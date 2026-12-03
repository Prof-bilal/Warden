import WardenMark from "@/components/bp/WardenMark";

export default function BoundaryExample() {
  return (
    <section id="boundary" className="home-section">
      <h2 className="accent-heading">Same tool. Smaller boundary.</h2>
      <p className="home-intro">
        The policy grants read access to one shared folder. Everything else the
        server tries in this session is refused.
      </p>

      <figure className="boundary-run">
        <div className="boundary-run-head">
          <span className="boundary-run-title">
            <WardenMark size={12} />
            Recorded run
          </span>
          <span className="boundary-run-meta">Filesystem MCP · Linux</span>
        </div>
        <video
          controls
          playsInline
          preload="metadata"
          poster="/videos/warden-boundary-terminal-poster.jpg"
          className="boundary-run-video"
        >
          <source src="/videos/warden-boundary-terminal.mp4" type="video/mp4" />
          Your browser cannot play this video.{" "}
          <a href="/videos/warden-boundary-terminal.mp4">Download the demo</a>.
        </video>
        <figcaption className="boundary-run-foot">
          <span className="boundary-run-policy">
            <span>Policy</span> <code>./policy.yaml</code>
          </span>
          <span>
            Captured from a real Linux run. One read allowed; every other
            request blocked.
          </span>
        </figcaption>
      </figure>
    </section>
  );
}
