export default function DocVideo({
  src,
  poster,
  caption,
}: {
  src: string;
  poster: string;
  caption: string;
}) {
  return (
    <figure className="mt-8 border border-hair bg-cell">
      <video
        controls
        playsInline
        preload="metadata"
        poster={poster}
        className="block aspect-video w-full bg-[#0b0d10]"
      >
        <source src={src} type="video/mp4" />
        Your browser cannot play this video.{" "}
        <a href={src}>Download the demo</a>.
      </video>
      <figcaption className="border-t border-hair px-4 py-3 text-sm leading-6 text-muted">
        {caption}
      </figcaption>
    </figure>
  );
}
