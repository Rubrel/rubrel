import audio from "../../../../core/blocks/schemas/audio.schema.json";
import embed from "../../../../core/blocks/schemas/embed.schema.json";
import video from "../../../../core/blocks/schemas/video.schema.json";

// The blocks that play something (F-EDIT-01, ADR 0102), after the ones that show a file: a video or a
// recording of the library, and a video of another site.
export default [video, audio, embed];
