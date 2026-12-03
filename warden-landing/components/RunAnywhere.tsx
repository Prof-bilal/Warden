import Link from "next/link";

type Tone = "passed" | "skipped" | "historical";

const TONE: Record<Tone, string> = {
  passed: "border-grant/40 bg-grant-subtle text-grant",
  skipped: "border-progress/40 bg-progress-subtle text-progress",
  historical: "border-hair bg-void text-muted",
};

const platforms: {
  name: string;
  backend: string;
  requirement: string;
  status: string;
  tone: Tone;
}[] = [
  {
    name: "Linux",
    backend: "BubbleWrap (bwrap)",
    requirement: "bwrap + strace",
    status: "CI proof passed",
    tone: "passed",
  },
  {
    name: "macOS",
    backend: "Seatbelt",
    requirement: "macOS 13+ · built in",
    status: "CI proof passed",
    tone: "passed",
  },
  {
    name: "Windows",
    backend: "AppContainer + WFP",
    requirement: "Windows 11 x64 · elevated shell for WFP",
    status: "Some checks skipped",
    tone: "skipped",
  },
  {
    name: "Docker",
    backend: "Docker fallback",
    requirement: "Docker Engine or Desktop",
    status: "Historical run",
    tone: "historical",
  },
];

export default function RunAnywhere() {
  return (
    <div className="home-proof-platforms" aria-labelledby="platforms-title">
      <h3 id="platforms-title" className="home-subheading">
        Run Warden on your machine
      </h3>
      <p className="home-intro">
        Warden uses OS-native sandboxing and runs locally. Statuses below reflect
        the latest recorded run for each backend; every row links to the evidence.
      </p>

      <div className="home-platforms-table">
        <table>
          <caption className="sr-only">
            Warden platform support and verification status
          </caption>
          <thead>
            <tr>
              <th scope="col">Platform</th>
              <th scope="col">Backend</th>
              <th scope="col">Requirements</th>
              <th scope="col">Status</th>
              <th scope="col">Evidence</th>
            </tr>
          </thead>
          <tbody>
            {platforms.map((platform) => (
              <tr key={platform.name}>
                <th scope="row">{platform.name}</th>
                <td>{platform.backend}</td>
                <td>{platform.requirement}</td>
                <td>
                  <span className={`home-status border ${TONE[platform.tone]}`}>
                    {platform.status}
                  </span>
                </td>
                <td>
                  <Link
                    href="/testing"
                    className="underline underline-offset-4 hover:text-ink"
                  >
                    Recorded run <span aria-hidden="true">→</span>
                  </Link>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="home-platforms-cards">
        {platforms.map((platform) => (
          <article key={platform.name} className="home-platform-card">
            <div className="home-platform-card-head">
              <h3>{platform.name}</h3>
              <span className={`home-status border ${TONE[platform.tone]}`}>
                {platform.status}
              </span>
            </div>
            <dl>
              <div>
                <dt>Backend</dt>
                <dd>{platform.backend}</dd>
              </div>
              <div>
                <dt>Requirements</dt>
                <dd>{platform.requirement}</dd>
              </div>
            </dl>
            <Link href="/testing" className="home-platform-evidence">
              Recorded run <span aria-hidden="true">→</span>
            </Link>
          </article>
        ))}
      </div>

      <p className="mt-4 text-sm text-muted">
        Audit coverage differs by backend. The gaps are documented in the{" "}
        <Link href="/docs/security">security model</Link>.
      </p>

      <div className="home-actions">
        <Link href="/docs/install">Check install requirements <span aria-hidden="true">→</span></Link>
      </div>
    </div>
  );
}
