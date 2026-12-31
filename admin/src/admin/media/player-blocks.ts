import audio from "../../../../core/blocks/schemas/audio.schema.json";
import embed from "../../../../core/blocks/schemas/embed.schema.json";
import file from "../../../../core/blocks/schemas/file.schema.json";
import video from "../../../../core/blocks/schemas/video.schema.json";

// The blocks of a file (F-MED-03) and those that play something (F-EDIT-01, ADR 0102): a video or a recording
// of the library, and a video of another site.
export default [file, video, audio, embed];
