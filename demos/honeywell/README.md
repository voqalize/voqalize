# Honeywell Building Solutions: Emily on buildings.honeywell.com

A Chrome extension and a brain that put Emily, a voice guide, on the live
[buildings.honeywell.com](https://buildings.honeywell.com/us/en) site. She talks like a senior
applications engineer. She explains the portfolio (fire, security, building automation and the
software on top), opens the right page, opens a product's tabs, points at what matters, and
plays the video that answers a question, starting at the right moment.

The site is server-rendered (Adobe AEM), so every link loads a whole new page. The call lives in
the extension's offscreen document, which means navigation never drops it.

## How it is built

- **A map, not a manual.** The prompt carries the category tree and the key brand and solution
  URLs, and the model supplies the domain knowledge. Nothing searches the web during a call.
- **Pre-indexed from the sitemap.** `backend/knowledge/build.py` crawls the sitemap into
  `pages.tsv` (path, title, description) and harvests every Vidyard video it finds into
  `videos.json`, with transcripts where Vidyard has them. `find_pages` and `find_video_moment`
  search those files in memory.
- **Typed moves.** The brain sends `honeywell.navigate`, `honeywell.play_video` and `core.show`.
  After each page load the page reports `page.changed`: its path, title, headings (a product
  page's tabs count as headings) and videos.
- **Videos.** A video on the current page plays where it sits, at the requested second. A video
  on another page is played after the brain navigates there and the page reports that it has
  arrived.

## Run it locally

1. Put the brain's secrets in `backend/.env` (gitignored):
   `VOQALIZE_AGENT_SECRET`, `VOQALIZE_CORTEX_URL` and `OPENAI_API_KEY`.
2. Start the brain: `backend/run-local.sh`. It dials Cortex, so no tunnel is needed.
3. Build the extension: `cd extension && pnpm install && node build.mjs`.
4. In `chrome://extensions`, turn on Developer mode, choose "Load unpacked" and pick
   `extension/dist`.
5. Open buildings.honeywell.com, click the extension and allow the microphone once.

Model: OpenAI `gpt-5.6-sol`, low reasoning. Voice: `aurivox-1/emily`, English.

## Hero scenes and the demo script

Each scene shows something the site alone cannot do: an expert answer, a jump straight to the
right page, or a video at the right moment. Say the lines below, or anything close to them.

### Fire for a hospital high-rise
Start on the home page.
- "I'm the facilities director for a twelve-storey hospital. We're replacing our fire alarm
  system. Where do I start?"
  She frames the choice (NOTIFIER vs Gamewell-FCI, addressable, voice evacuation) and opens fire
  solutions.
- "What's the difference between NOTIFIER and Gamewell-FCI?"
- "Can it cut the labour of NFPA 72 testing?"
  She names Self Test and opens its page.

### ERCES: radio coverage for first responders
- "The fire marshal says our building fails radio coverage for first responders. What do I
  need?"
  She explains ERCES/BDA and AHJ enforcement, and opens `/us/en/solutions/fire/bda`.
- "Do you have a video on that?"
  She plays the ERCES video on the page.

### A building automation integrator
- "I'm an integrator. When would I use Niagara WEBs-N4 versus Spyder or CIPer controllers?"
- "Show me the CIPer Model 50."
  She opens the product page.
- "What are its specifications?"
  She opens the Specifications tab.

### EBI One and Forge Cognition (a video at a moment)
- "We run EBI today. What's EBI One, and what does the AI actually do?"
  She opens the EBI One page.
- "Show me the autonomy part."
  She plays "EBI - Autonomy & AI" in place.

### Predictive maintenance (a video at a moment)
- "Our chillers fail without warning. Does Honeywell do predictive maintenance?"
- "Is there a video where I can see how it raises service cases?"
  She navigates to the connected-solutions page and starts Forge Performance+ at the moment
  where the AI diagnoses issues and creates service cases.

### Security for an airport
- "We're a mid-size airport. What would you use for access control across terminals?"
  She opens Pro-Watch and can play the airports video.

### Find a partner (Emily fills Honeywell's own form)

- Say: "I need a fire and life safety partner for Notifier in Beverly Hills."
- Emily opens Find a Partner, chooses Fire & Life Safety and Notifier, and searches
  Honeywell's partner locator (Bullseye, a cross-origin frame) near Beverly Hills, CA.
  She names the nearest partner, its town and distance, and gives the phone number.
- Leave something out ("find me a partner near me") and she asks for it: the area, then
  the brand that area lists. A brand implies its area (Notifier is fire), and an area with
  one brand needs no brand.
- How: the `honeywell.find_partner` move sets the page's two selects; `partner-frame.js`,
  which runs inside the locator's frame, sets the country, types the place and searches,
  and posts the results back to the page. The brain's `find_partner` tool waits for that
  result so Emily can say who was found.

### Close
- "So, in one sentence, what does Honeywell give me that a point vendor doesn't?"

## The pitch

Honeywell's catalogue spans thousands of pages and several brands, and the buyer is usually an
expert with a specific problem. Emily turns the catalogue into a conversation that knows the
domain, and she uses the site's own pages and videos as her visual aids. She needs no changes to
the site: here the extension provides the seam, and on Honeywell's own site it would be a
script tag.
