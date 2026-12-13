import { Plus } from "./icons";

const QA = [
  ["What does macflock do?",
    "It is a batch inference queue for Macs. You submit a file of texts or prompts, the server splits it into small subtasks, and every idle Mac in your pool pulls subtasks, runs them on Ollama or Apple's MLX and sends the results back. It lives in your menu bar."],
  ["How is it different from exo?",
    "exo pools memory so one very large model can run across several Macs. macflock pools idle time so many small jobs can run in parallel. If you need a 70B model, use exo. If you need 50,000 embeddings by morning, use macflock."],
  ["Will it drain my battery or slow me down?",
    "No. By default a Mac only works when it is on power, has been idle for a few minutes, is not thermally throttled and has free memory. You can change each of those in the menu bar, for one Mac or the whole pool. The moment you come back it finishes its current chunk and unloads the model."],
  ["What happens if a Mac sleeps mid job?",
    "Every claimed subtask has a 90 second lease kept alive by a heartbeat. If a Mac sleeps or drops off, the lease expires, the watchdog requeues the work and another Mac finishes it. Nothing is lost."],
  ["Which models can it run?",
    "Anything Ollama serves that fits in a single Mac's free memory, like nomic-embed-text for embeddings and 1.5B to 14B language models, plus MLX models from Hugging Face for text generation. Each Mac only gets jobs for models it has."],
  ["Can it train models?",
    "Not across Macs: training has to sync every step, which Wi-Fi and Macs that come and go are bad at. What the pool does well is write the training data, thousands of independent prompts, so one Mac can then fine-tune a smaller model with LoRA on MLX. The repo has two experiments that do exactly that."],
  ["Do my Macs need to be on the same network?",
    "On the same Wi-Fi they find the pool by themselves. Anywhere else, put them on Tailscale and join with the pool Mac's Tailscale name."],
  ["Is this made by Apple?",
    "No. macflock is an independent open source project inspired by Apple's Minions paper, which described this design for Apple's internal fleet but did not release code."],
  ["What does it cost?",
    "Nothing. It is MIT licensed and runs on hardware you already own."],
];

export function Faq() {
  return (
    <section className="faq" id="faq">
      <div className="container faq-grid">
        <h2 className="h2">Before you ask.</h2>
        <div className="faq-list">
          {QA.map(([q, a], i) => (
            <details key={q} open={i === 0}>
              <summary>{q}<span className="faq-plus"><Plus size={16} /></span></summary>
              <p>{a}</p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}
