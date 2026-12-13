import { Nav } from "@/components/Nav";
import { Hero } from "@/components/Hero";
import { Features } from "@/components/Features";
import { Understands } from "@/components/Understands";
import { Results } from "@/components/Results";
import { Training } from "@/components/Training";
import { Night } from "@/components/Night";
import { GetStarted } from "@/components/GetStarted";
import { Install } from "@/components/Install";
import { Faq } from "@/components/Faq";
import { Footer } from "@/components/Footer";
import { Reveal } from "@/components/Reveal";

export default function Home() {
  return (
    <>
      <Nav />
      <main>
        <Hero />
        <Features />
        <Understands />
        <Results />
        <Training />
        <Night />
        <GetStarted />
        <Install />
        <Faq />
      </main>
      <Footer />
      <Reveal />
    </>
  );
}
